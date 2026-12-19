package click

import (
	"log/slog"
	"net/netip"

	"github.com/oschwald/maxminddb-golang/v2"
)

type CountryResolver struct {
	reader *maxminddb.Reader
}

func NewCountryResolver(path string) (*CountryResolver, error) {
	reader, err := maxminddb.Open(path)
	if err != nil {
		return nil, err
	}

	return &CountryResolver{reader}, nil
}

// CountryCode returns the ISO country code, or "" if it is unknown.
func (r *CountryResolver) CountryCode(addr netip.Addr) string {
	var record struct {
		Country struct {
			ISOCode string `maxminddb:"iso_code"`
		} `maxminddb:"country"`
	}

	if err := r.reader.Lookup(addr).Decode(&record); err != nil {
		slog.Warn("country lookup failed", slog.Any("error", err))
		return ""
	}

	return record.Country.ISOCode
}

func (r *CountryResolver) Close() error {
	return r.reader.Close()
}
