package volcengine

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/sirupsen/logrus"
	"github.com/volcengine/volcengine-go-sdk/service/dns"
	"github.com/volcengine/volcengine-go-sdk/volcengine"
	"github.com/volcengine/volcengine-go-sdk/volcengine/credentials"
	"sigs.k8s.io/external-dns/endpoint"
	"sigs.k8s.io/external-dns/plan"
	"sigs.k8s.io/external-dns/provider"
)

// Provider is a provider for Volcengine.
type Provider struct {
	provider.BaseProvider

	domainFilter endpoint.DomainFilterInterface
	regionID     string
	dnsClient    dnsAPI
}

// Config is the configuration for the Volcengine provider.
type Config struct {
	RegionID     string
	Credentials  *credentials.Credentials
	DomainFilter []string
}

type Option func(*Config)

func defaultConfig() *Config {
	return &Config{}
}

// NewVolcengineProvider creates a new Volcengine provider.
func NewVolcengineProvider(options []Option) (*Provider, error) {
	var err error
	c := defaultConfig()
	for _, option := range options {
		option(c)
	}
	p := &Provider{
		regionID: c.RegionID,
	}

	p.dnsClient, err = NewDNSWrapper(c.RegionID, c.Credentials)
	if err != nil {
		return nil, fmt.Errorf("failed to create dns wrapper: %v", err)
	}

	if len(c.DomainFilter) > 0 {
		p.domainFilter = endpoint.NewDomainFilter(c.DomainFilter)
	} else {
		p.domainFilter = endpoint.NewDomainFilter([]string{})
	}

	return p, nil
}

func (p *Provider) GetDomainFilter() endpoint.DomainFilterInterface {
	return p.domainFilter
}

// Records returns the list of endpoints for the provider.
func (p *Provider) Records(ctx context.Context) (endpoints []*endpoint.Endpoint, err error) {
	logrus.Infof("List Volcengine records, region: %s", p.regionID)
	
	// Step 1: List all zones
	zones, err := p.dnsClient.ListZones(ctx)
	if err != nil {
		return nil, err
	}

	// Step 2: Iterate over zones and get records
	for _, zone := range zones {
		if !p.domainFilter.Match(volcengine.StringValue(zone.ZoneName)) {
			logrus.Debugf("Skip zone %s by domainFilter", volcengine.StringValue(zone.ZoneName))
			continue
		}

		records, err := p.dnsClient.GetRecords(ctx, int64(volcengine.Int32Value(zone.ZID)))
		if err != nil {
			logrus.Errorf("Failed to get records for zone %s: %v", volcengine.StringValue(zone.ZoneName), err)
			return nil, err
		}

		if len(records) == 0 {
			continue
		}

		// Step 3: Convert records to endpoints
		recordsMap := groupRecords(records)
		for _, recordList := range recordsMap {
			if len(recordList) == 0 {
				continue
			}
			record := recordList[0]
			dnsName := getDNSName(record.Host, volcengine.StringValue(zone.ZoneName))
			ttl := record.TTL
			targets := make([]string, 0)
			for _, r := range recordList {
				target := r.Target
				if record.Type == "TXT" {
					target = unescapeTXTRecordValue(target)
				}
				if record.Type == "CNAME" {
					target = normalizeDomain(target)
				}
				targets = append(targets, target)
			}
			endpoints = append(endpoints, endpoint.NewEndpointWithTTL(dnsName, record.Type, endpoint.TTL(ttl), targets...))
		}
	}

	return endpoints, nil
}

// ApplyChanges applies the given changes to the provider.
func (p *Provider) ApplyChanges(ctx context.Context, changes *plan.Changes) error {
	if changes == nil {
		return nil
	}
	logrus.Infof("ApplyChanges to Volcengine DNS: %+v", *changes)

	// Step 1: Get all zones to map Name -> ZID
	zones, err := p.dnsClient.ListZones(ctx)
	if err != nil {
		return err
	}
	zoneNameIDMapper := provider.ZoneIDName{}
	for _, zoneinfo := range zones {
		zid := *zoneinfo.ZID
		zoneNameIDMapper[strconv.FormatInt(int64(zid), 10)] = *zoneinfo.ZoneName
	}

	toCreate := make([]*endpoint.Endpoint, 0)
	toDelete := make([]*endpoint.Endpoint, 0)
	toUpdate := make([]*endpoint.Endpoint, 0)

	toCreate = append(toCreate, changes.Create...)
	toDelete = append(toDelete, changes.Delete...)
	toUpdate = append(toUpdate, changes.UpdateNew...)

	if len(toDelete) > 0 {
		if err := p.deleteRecords(ctx, zoneNameIDMapper, toDelete); err != nil {
			return err
		}
	}

	if len(toCreate) > 0 {
		if err := p.createRecords(ctx, zoneNameIDMapper, toCreate); err != nil {
			return err
		}
	}

	if len(toUpdate) > 0 {
		if err := p.updateRecords(ctx, zoneNameIDMapper, toUpdate); err != nil {
			return err
		}
	}

	return nil
}

func (p *Provider) createRecords(ctx context.Context, zoneMap provider.ZoneIDName, endpoints []*endpoint.Endpoint) error {
	if len(endpoints) == 0 {
		return nil
	}

	endpointsByZone := separateChange(zoneMap, endpoints)
	for zid, eps := range endpointsByZone {
		zidInt, err := strconv.ParseInt(zid, 10, 64)
		if err != nil {
			logrus.Errorf("Failed to parse zid: %s", zid)
			return err
		}
		zoneName := zoneMap[zid]

		for _, ep := range eps {
			host, domain := splitDNSName(ep.DNSName, zoneName)
			if domain == "" {
				logrus.Errorf("Failed to parse domain: %s, zoneId: %d, zoneName: %s", ep.DNSName, zidInt, zoneName)
				continue
			}
			ttl := int32(ep.RecordTTL)
			if ttl == 0 {
				ttl = 300 // Default TTL
			}

			for _, target := range ep.Targets {
				value := target
				if ep.RecordType == "TXT" {
					value = escapeTXTRecordValue(value)
				}
				if ep.RecordType == "CNAME" {
					value = completeCNAMEValue(value)
				}
				err := p.dnsClient.CreateRecord(ctx, zidInt, host, ep.RecordType, value, ttl)
				if err != nil {
					logrus.Errorf("Failed to create record %s: %v", ep.DNSName, err)
					// Continue to next record? Or fail? Reference implementation continues mostly but returns err at end?
					// Reference batch creates. Here I do single create.
					return err
				}
			}
		}
	}
	return nil
}

func (p *Provider) deleteRecords(ctx context.Context, zoneMap provider.ZoneIDName, endpoints []*endpoint.Endpoint) error {
	endpointsByZone := separateChange(zoneMap, endpoints)
	for zid, eps := range endpointsByZone {
		zidInt, err := strconv.ParseInt(zid, 10, 64)
		if err != nil {
			return err
		}
		zoneName := zoneMap[zid]

		// Fetch existing records for the zone to find IDs
		existingRecords, err := p.dnsClient.GetRecords(ctx, zidInt)
		if err != nil {
			return err
		}

		for _, ep := range eps {
			host, _ := splitDNSName(ep.DNSName, zoneName)
			for _, target := range ep.Targets {
				value := target
				if ep.RecordType == "TXT" {
					value = escapeTXTRecordValue(value)
				}
				if ep.RecordType == "CNAME" {
					value = normalizeDomain(value)
				}

				// Find record ID
				for _, r := range existingRecords {
					if volcengine.StringValue(r.Host) == host && volcengine.StringValue(r.Type) == ep.RecordType {
						rValue := volcengine.StringValue(r.Value)
						if ep.RecordType == "CNAME" {
							rValue = normalizeDomain(rValue)
						}
						
						if rValue == value {
							err := p.dnsClient.DeleteRecord(ctx, zidInt, volcengine.StringValue(r.RecordID))
							if err != nil {
								return err
							}
						}
					}
				}
			}
		}
	}
	return nil
}

func (p *Provider) updateRecords(ctx context.Context, zoneMap provider.ZoneIDName, endpoints []*endpoint.Endpoint) error {
	endpointsByZone := separateChange(zoneMap, endpoints)
	for zid, eps := range endpointsByZone {
		zidInt, err := strconv.ParseInt(zid, 10, 64)
		if err != nil {
			return err
		}
		zoneName := zoneMap[zid]

		// Fetch existing records
		existingRecords, err := p.dnsClient.GetRecords(ctx, zidInt)
		if err != nil {
			return err
		}

		for _, ep := range eps {
			host, _ := splitDNSName(ep.DNSName, zoneName)
			
			// Identify records belonging to this (Host, Type)
			relevantRecords := make([]*dns.RecordForListRecordsOutput, 0)
			for _, r := range existingRecords {
				if volcengine.StringValue(r.Host) == host && volcengine.StringValue(r.Type) == ep.RecordType {
					relevantRecords = append(relevantRecords, r)
				}
			}

			// Sync targets
			// 1. Delete records not in new targets
			for _, r := range relevantRecords {
				rValue := volcengine.StringValue(r.Value)
				if ep.RecordType == "TXT" {
					rValue = unescapeTXTRecordValue(rValue)
				}
				if ep.RecordType == "CNAME" {
					rValue = normalizeDomain(rValue)
				}
				
				found := false
				for _, target := range ep.Targets {
					if target == rValue {
						found = true
						break
					}
				}

				if !found {
					// Delete
					p.dnsClient.DeleteRecord(ctx, zidInt, volcengine.StringValue(r.RecordID))
				} else {
					// Update TTL if needed
					if ep.RecordTTL.IsConfigured() && int64(ep.RecordTTL) != int64(volcengine.Int32Value(r.TTL)) {
						p.dnsClient.UpdateRecord(ctx, zidInt, volcengine.StringValue(r.RecordID), host, ep.RecordType, volcengine.StringValue(r.Value), int32(ep.RecordTTL))
					}
				}
			}

			// 2. Create records for new targets not in existing
			for _, target := range ep.Targets {
				found := false
				for _, r := range relevantRecords {
					rValue := volcengine.StringValue(r.Value)
					if ep.RecordType == "TXT" {
						rValue = unescapeTXTRecordValue(rValue)
					}
					if ep.RecordType == "CNAME" {
						rValue = normalizeDomain(rValue)
					}
					if target == rValue {
						found = true
						break
					}
				}

				if !found {
					value := target
					if ep.RecordType == "TXT" {
						value = escapeTXTRecordValue(value)
					}
					if ep.RecordType == "CNAME" {
						value = completeCNAMEValue(value)
					}
					ttl := int32(ep.RecordTTL)
					if ttl == 0 {
						ttl = 300
					}
					p.dnsClient.CreateRecord(ctx, zidInt, host, ep.RecordType, value, ttl)
				}
			}
		}
	}
	return nil
}

func separateChange(zoneMap provider.ZoneIDName, endpoints []*endpoint.Endpoint) map[string][]*endpoint.Endpoint {
	createsByZone := make(map[string][]*endpoint.Endpoint)
	for zid := range zoneMap {
		createsByZone[zid] = make([]*endpoint.Endpoint, 0)
	}
	for _, ep := range endpoints {
		zone, _ := zoneMap.FindZone(ep.DNSName)
		if zone != "" {
			createsByZone[zone] = append(createsByZone[zone], ep)
		}
	}
	return createsByZone
}

func groupRecords(records []*dns.RecordForListRecordsOutput) map[string][]Record {
	endpointMap := make(map[string][]Record)
	for _, record := range records {
		key := volcengine.StringValue(record.Type) + ":" + volcengine.StringValue(record.Host)
		endpointMap[key] = append(endpointMap[key], Record{
			Host:     volcengine.StringValue(record.Host),
			Type:     volcengine.StringValue(record.Type),
			TTL:      int(volcengine.Int32Value(record.TTL)),
			Target:   volcengine.StringValue(record.Value),
			RecordID: volcengine.StringValue(record.RecordID),
		})
	}
	return endpointMap
}

func escapeTXTRecordValue(value string) string {
	if strings.HasPrefix(value, "\"heritage=") {
		return strings.ReplaceAll(value, "\"", "")
	}
	if strings.Contains(value, "\"") {
		return value
	}
	return fmt.Sprintf("\"%s\"", value)
}

func unescapeTXTRecordValue(value string) string {
	if strings.HasPrefix(value, "heritage=") {
		return fmt.Sprintf("\"%s\"", value)
	}
	return strings.Trim(value, "\"")
}
