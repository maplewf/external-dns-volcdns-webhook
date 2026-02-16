package volcengine

import (
	"fmt"
	"strings"

	"github.com/sirupsen/logrus"
)

// MaskSecret masks the secret with ****
func MaskSecret(secret string) string {
	if len(secret) <= 8 {
		return "****"
	}
	return secret[:4] + "********" + secret[len(secret)-4:]
}

// BatchForEach splits the items into batches and calls the function for each batch.
func BatchForEach[T any, R any](items []T, batchSize int, f func([]T) ([]R, error)) ([]R, error) {
	if batchSize <= 0 {
		return nil, fmt.Errorf("batch size must be greater than 0")
	}
	n := len(items)
	if n == 0 {
		return []R{}, nil
	}
	var all []R
	for i := 0; i < n; i += batchSize {
		end := i + batchSize
		if end > n {
			end = n
		}
		part, err := f(items[i:end])
		if err != nil {
			return nil, err
		}
		all = append(all, part...)
	}

	return all, nil
}

// QueryAll is a generic pagination function: query is responsible for cloning, setting page number, and returning (data, total, err)
func QueryAll[T any](
	pageSize int,
	query func(int, int) ([]T, int, error),
) ([]T, error) {

	if pageSize <= 0 {
		return nil, fmt.Errorf("pageSize must be greater than 0")
	}
	var all []T
	pageNum := 1
	for {
		data, total, err := query(pageNum, pageSize)
		if err != nil {
			return nil, err
		}
		all = append(all, data...)
		if pageNum*pageSize >= total {
			break
		}
		pageNum++
	}

	return all, nil
}

func getDNSName(host, domain string) string {
	if host == "@" {
		return domain
	}
	return host + "." + domain
}

func splitDNSName(dnsName, zoneName string) (host string, domain string) {
	name := strings.TrimSuffix(dnsName, ".")
	if strings.HasSuffix(name, "."+zoneName) {
		host = name[0 : len(name)-len(zoneName)-1]
		domain = zoneName
	} else if name == zoneName {
		domain = zoneName
		host = ""
	}

	if host == "" {
		host = "@"
	}
	return host, domain
}

func normalizeDomain(value string) string {
	return strings.TrimSuffix(value, ".")
}

func completeCNAMEValue(value string) string {
	if !strings.HasSuffix(value, ".") {
		return value + "."
	}
	return value
}

type LoggerAdapter struct {
	*logrus.Entry
}

func NewLoggerAdapter(logger *logrus.Entry) *LoggerAdapter {
	return &LoggerAdapter{logger}
}

func (l *LoggerAdapter) Log(args ...interface{}) {
	l.Entry.Log(l.Logger.GetLevel(), args...)
}
