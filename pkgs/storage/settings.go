package storage

import (
	"cmp"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"
)

func ReadSettings() (Settings, error) {
	settings := Settings{PublicURL: strings.TrimSuffix(os.Getenv(publicURLSetting), "/")}
	if parsed, err := url.Parse(settings.PublicURL); settings.PublicURL != "" && (err != nil || parsed.Host == "" || parsed.RawQuery != "" || parsed.Scheme != "https" && parsed.Scheme != "http") {
		return Settings{}, fmt.Errorf("%w: %s is %q, use an address such as https://media.example.com", ErrSetting, publicURLSetting, settings.PublicURL)
	}
	for name, setting := range map[string]struct {
		target   *time.Duration
		standard string
	}{
		uploadLifetimeSetting: {&settings.UploadLifetime, "15m"},
		viewLifetimeSetting:   {&settings.ViewLifetime, "6h"},
		cleanAfterSetting:     {&settings.CleanAfter, "24h"},
	} {
		value := cmp.Or(os.Getenv(name), setting.standard)
		parsed, err := time.ParseDuration(value)
		if err != nil || parsed < shortestLifetime || parsed > longestLifetime {
			return Settings{}, fmt.Errorf("%w: %s is %q, use a time from 1m to 168h, such as %s", ErrSetting, name, value, setting.standard)
		}
		*setting.target = parsed
	}
	longest := settings.UploadLifetimeOf(MaximumSize)
	if settings.CleanAfter < longest {
		return Settings{}, fmt.Errorf("%w: %s must be at least %s, or uploads would be removed before they finish", ErrSetting, cleanAfterSetting, longest.Round(time.Minute))
	}
	return settings, nil
}

func (settings Settings) UploadLifetimeOf(size int64) time.Duration {
	return max(settings.UploadLifetime, time.Duration(size/slowestUpload)*time.Second)
}

func (settings Settings) PublicLink(key string) string {
	if settings.PublicURL != "" {
		return settings.PublicURL + "/" + key
	}
	return Path + key
}
