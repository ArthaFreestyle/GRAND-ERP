package config

import (
	"strings"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/spf13/viper"
)

// SiplahConfig carries the SIPLah sync job's settings. Worker-only.
type SiplahConfig struct {
	BaseURL  string
	Email    string
	Password string
	Interval time.Duration
	Timeout  time.Duration

	// KirimProduk lets the job create queued products on the live storefront, one
	// request every JedaKirim.
	KirimProduk bool
	// NonaktifkanProduk lets the job switch off the listing of a product retired here.
	NonaktifkanProduk bool
	JedaKirim         time.Duration
}

// Aktif reports whether the sync has an account to run as.
func (c *SiplahConfig) Aktif() bool {
	return c.Email != "" && c.Password != ""
}

// NewSiplahConfig reads the siplah.* settings. Missing credentials follow
// NewGeminiConfig rather than jwt.secret: the sync is simply not scheduled, since a
// worker that refuses to boot would take the other jobs down with it. A bad interval
// or timeout is still fatal, but only when the job is actually going to run.
func NewSiplahConfig(cfg *viper.Viper, log *logrus.Logger) *SiplahConfig {
	siplah := &SiplahConfig{
		BaseURL: cfg.GetString("siplah.base_url"),
		Email:   strings.TrimSpace(cfg.GetString("siplah.email")),
		// Not trimmed: a space can be a legitimate part of a password.
		Password: cfg.GetString("siplah.password"),
		Interval: cfg.GetDuration("siplah.interval"),
		Timeout:  time.Duration(cfg.GetInt64("siplah.timeout_seconds")) * time.Second,

		KirimProduk:       cfg.GetBool("siplah.kirim_produk"),
		NonaktifkanProduk: cfg.GetBool("siplah.nonaktifkan_produk"),
		JedaKirim:         cfg.GetDuration("siplah.jeda_kirim"),
	}

	if !siplah.Aktif() {
		return siplah
	}

	if siplah.Interval <= 0 {
		log.WithField("siplah.interval", cfg.GetString("siplah.interval")).
			Fatal("siplah.interval must be a positive duration, e.g. \"1h\"")
	}

	// Zero means "no timeout" to net/http, which would let one hung request stall the
	// job forever.
	if siplah.Timeout <= 0 {
		log.Fatal("siplah.timeout_seconds must be positive")
	}

	// Without a pause the job would hammer a server that is not ours.
	if (siplah.KirimProduk || siplah.NonaktifkanProduk) && siplah.JedaKirim <= 0 {
		log.WithField("siplah.jeda_kirim", cfg.GetString("siplah.jeda_kirim")).
			Fatal("siplah.jeda_kirim must be a positive duration, e.g. \"3s\"")
	}

	return siplah
}

// SiplahPembeliConfig carries the cart fill's settings. Web-only: the fill runs in the
// web process (see usecase.SiplahKeranjangUseCase). It needs no account of its own; each
// request brings the buyer's session.
type SiplahPembeliConfig struct {
	// BaseURL is the buyer storefront, a different host from the seller portal.
	BaseURL string
	Timeout time.Duration
	// Jeda is the pause between two items of one fill.
	Jeda time.Duration
}

// NewSiplahPembeliConfig reads siplah.pembeli_base_url, siplah.jeda_keranjang, and the
// shared siplah.timeout_seconds. Fatal on a bad value, since web cannot serve the route
// without them and every key has a default.
func NewSiplahPembeliConfig(cfg *viper.Viper, log *logrus.Logger) *SiplahPembeliConfig {
	c := &SiplahPembeliConfig{
		BaseURL: cfg.GetString("siplah.pembeli_base_url"),
		Timeout: time.Duration(cfg.GetInt64("siplah.timeout_seconds")) * time.Second,
		Jeda:    cfg.GetDuration("siplah.jeda_keranjang"),
	}

	if c.Timeout <= 0 {
		log.Fatal("siplah.timeout_seconds must be positive")
	}

	if c.Jeda <= 0 {
		log.WithField("siplah.jeda_keranjang", cfg.GetString("siplah.jeda_keranjang")).
			Fatal("siplah.jeda_keranjang must be a positive duration, e.g. \"1s\"")
	}

	return c
}
