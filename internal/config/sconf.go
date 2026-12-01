package config

import "errors"

type SConf struct {
	BitBrowser           BitBrowserConfig           `toml:"bitbrowser"`
	PublicationBatch     PublicationBatchConfig     `toml:"publication_batch"`
	PublicationExecution PublicationExecutionConfig `toml:"publication_execution"`
}

func (c SConf) Validate() error {
	limits := c.PublicationBatch
	switch {
	case c.BitBrowser.ObservationFreshFor.Duration < 0:
		return errors.New("sconf/sconf.toml: bitbrowser.observation_fresh_for must not be negative")
	case limits.MaxCandidates < 0 || limits.MaxCandidates > 10000:
		return errors.New("sconf/sconf.toml: publication_batch.max_candidates out of range")
	case limits.MaxConcurrency < 0 || limits.MaxConcurrency > 10000:
		return errors.New("sconf/sconf.toml: publication_batch.max_concurrency out of range")
	case limits.MaxGroupIntervalSeconds < 0 || int64(limits.MaxGroupIntervalSeconds) > 4294967295:
		return errors.New("sconf/sconf.toml: publication_batch.max_group_interval_seconds out of range")
	default:
		return nil
	}
}
