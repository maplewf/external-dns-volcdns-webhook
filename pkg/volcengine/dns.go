package volcengine

import (
	"context"
	"fmt"

	"github.com/sirupsen/logrus"
	"github.com/volcengine/volcengine-go-sdk/service/dns"
	"github.com/volcengine/volcengine-go-sdk/volcengine"
	"github.com/volcengine/volcengine-go-sdk/volcengine/credentials"
	"github.com/volcengine/volcengine-go-sdk/volcengine/request"
	"github.com/volcengine/volcengine-go-sdk/volcengine/session"
)

var (
	defaultPageSize  = 100
	defaultBatchSize = 100

	defaultRecordRemark = "managed by external-dns"
)

type Record struct {
	Host     string `json:"host"`
	Type     string `json:"type"`
	TTL      int    `json:"ttl"`
	Target   string `json:"target"`
	RecordID string `json:"record_id"`
	ZID      int64  `json:"zid"`
}

type dnsAPI interface {
	ListZones(ctx context.Context) ([]*dns.ZoneForListZonesOutput, error)
	GetRecords(ctx context.Context, zid int64) ([]*dns.RecordForListRecordsOutput, error)
	CreateRecord(ctx context.Context, zoneID int64, host, recordType, target string, TTL int32) error
	UpdateRecord(ctx context.Context, zoneID int64, recordID string, host, recordType, target string, TTL int32) error
	DeleteRecord(ctx context.Context, zoneID int64, recordID string) error
}

var _ dnsAPI = &DNSWrapper{}

// dnsClient is an interface that contains only the methods actually used by DNSWrapper
type dnsClient interface {
	ListZonesWithContext(ctx context.Context, input *dns.ListZonesInput, options ...request.Option) (*dns.ListZonesOutput, error)
	ListRecordsWithContext(ctx context.Context, input *dns.ListRecordsInput, options ...request.Option) (*dns.ListRecordsOutput, error)
	CreateRecordWithContext(ctx context.Context, input *dns.CreateRecordInput, options ...request.Option) (*dns.CreateRecordOutput, error)
	UpdateRecordWithContext(ctx context.Context, input *dns.UpdateRecordInput, options ...request.Option) (*dns.UpdateRecordOutput, error)
	DeleteRecordWithContext(ctx context.Context, input *dns.DeleteRecordInput, options ...request.Option) (*dns.DeleteRecordOutput, error)
}

// DNSWrapper is a wrapper for the DNS API.
type DNSWrapper struct {
	client dnsClient
}

// NewDNSWrapper creates a new DNS wrapper.
func NewDNSWrapper(regionID string, credentials *credentials.Credentials) (*DNSWrapper, error) {
	c := volcengine.NewConfig().
		WithRegion(regionID).
		WithCredentials(credentials).
		WithLogger(NewLoggerAdapter(logrus.StandardLogger().WithField("client", "dns")))
	s, err := session.NewSession(c)
	if err != nil {
		logrus.Errorf("Failed to create volcengine session: %v", err)
		return nil, err
	}
	dc := dns.New(s)

	return &DNSWrapper{
		client: dc,
	}, nil
}

// CreateRecord creates a new record.
func (w *DNSWrapper) CreateRecord(ctx context.Context, zoneID int64, host, recordType, target string, TTL int32) error {
	request := &dns.CreateRecordInput{
		Host:   &host,
		Type:   &recordType,
		Value:  &target,
		ZID:    &zoneID,
		TTL:    &TTL,
		Remark: volcengine.String(defaultRecordRemark),
	}
	resp, err := w.client.CreateRecordWithContext(ctx, request)
	logrus.Tracef("Create record request: %+v, resp: %+v", request, resp)
	if err != nil || resp.Metadata.Error != nil {
		return fmt.Errorf("failed to create record, err: %v, resp: %v", err, resp)
	}

	logrus.Infof("Successfully created volcengine record: %+v", resp)
	return nil
}

// UpdateRecord updates a record.
func (w *DNSWrapper) UpdateRecord(ctx context.Context, zoneID int64, recordID string, host, recordType, target string, TTL int32) error {
	// Line is required for update
	defaultLine := "default"
	req := &dns.UpdateRecordInput{
		RecordID: &recordID,
		Host:     &host,
		Type:     &recordType,
		Value:    &target,
		TTL:      &TTL,
		Line:     &defaultLine,
	}
	resp, err := w.client.UpdateRecordWithContext(ctx, req)
	logrus.Tracef("Update record request: %+v, resp: %+v", req, resp)
	if err != nil || resp.Metadata.Error != nil {
		return fmt.Errorf("failed to update record, err: %v, resp: %v", err, resp)
	}
	logrus.Infof("Successfully updated volcengine record: %+v", resp)
	return nil
}

// DeleteRecord deletes a record.
func (w *DNSWrapper) DeleteRecord(ctx context.Context, zoneID int64, recordID string) error {
	req := &dns.DeleteRecordInput{
		RecordID: &recordID,
	}
	resp, err := w.client.DeleteRecordWithContext(ctx, req)
	logrus.Tracef("Delete record request: %+v, resp: %+v", req, resp)
	if err != nil || resp.Metadata.Error != nil {
		return fmt.Errorf("failed to delete record, err: %v, resp: %v", err, resp)
	}
	logrus.Infof("Successfully deleted volcengine record: %+v", resp)
	return nil
}

// GetRecords returns the list of records.
func (w *DNSWrapper) GetRecords(ctx context.Context, zid int64) ([]*dns.RecordForListRecordsOutput, error) {
	res, err := QueryAll(defaultPageSize, func(pageNum, pageSize int) ([]*dns.RecordForListRecordsOutput, int, error) {
		req := dns.ListRecordsInput{
			ZID:        &zid,
			PageSize:   volcengine.Int32(int32(pageSize)),
			PageNumber: volcengine.Int32(int32(pageNum)),
		}
		resp, err := w.client.ListRecordsWithContext(ctx, &req)
		logrus.Tracef("List records req: %s, resp: %+v", req, resp)
		if err != nil || resp.Metadata.Error != nil {
			return nil, 0, fmt.Errorf("failed to list records, err: %v, resp: %v", err, resp)
		}
		return resp.Records, int(volcengine.Int32Value(resp.TotalCount)), nil
	})
	if err != nil {
		logrus.Errorf("Failed to list records: %v", err)
		return nil, err
	}

	logrus.Debugf("Successfully list records: %+v", res)
	return res, nil
}

// ListZones lists all zones.
func (w *DNSWrapper) ListZones(ctx context.Context) ([]*dns.ZoneForListZonesOutput, error) {
	zones, err := QueryAll(defaultPageSize, func(pageNum, pageSize int) ([]*dns.ZoneForListZonesOutput, int, error) {
		req := &dns.ListZonesInput{
			PageSize:   volcengine.Int32(int32(pageSize)),
			PageNumber: volcengine.Int32(int32(pageNum)),
		}
		resp, err := w.client.ListZonesWithContext(ctx, req)
		logrus.Tracef("List volcengine zones: req: %s, resp: %s", req, resp)
		if err != nil || resp.Metadata.Error != nil {
			return nil, 0, fmt.Errorf("failed to list volcengine zones, err: %v, resp: %v", err, resp)
		}
		return resp.Zones, int(volcengine.Int32Value(resp.Total)), nil
	})
	if err != nil {
		logrus.Errorf("Failed to list volcengine zones: %v", err)
		return nil, err
	}

	logrus.Debugf("Successfully list volcengine zones: %+v", zones)
	return zones, nil
}
