package config

import (
	"maps"
	"path/filepath"
)

// Registration describes how the loader treats a part without knowing its type.
type Registration struct {
	name     string
	defaults func() any
	load     func(path string, c *Config) error
	required bool
}

func (r Registration) Name() string { return r.name }

// Part is an app-owned key with one default and one validation routine.
type Part[T any] struct {
	name     string
	defaults func() T
	check    func(*T) error
}

func NewPart[T any](name string, defaults func() T, check func(*T) error) Part[T] {
	return Part[T]{name: name, defaults: defaults, check: check}
}

func (p Part[T]) Registration() Registration {
	return Registration{
		name: p.name, defaults: func() any { return p.defaults() },
		load: func(path string, c *Config) error {
			value := p.defaults()
			err := ReadPart(path, &value, p.check)
			p.Set(c, value)
			return err
		},
	}
}

func (p Part[T]) Required() Registration {
	entry := p.Registration()
	entry.required = true
	return entry
}

func (p Part[T]) Deferred() Registration {
	entry := p.Registration()
	entry.load = nil
	return entry
}

func (p Part[T]) Get(c Config) T {
	if value, ok := c.values[p.name]; ok {
		return value.(T)
	}
	return p.defaults()
}

func (p Part[T]) Set(c *Config, value T) {
	c.values = maps.Clone(c.values)
	if c.values == nil {
		c.values = map[string]any{}
	}
	c.values[p.name] = value
}

func (p Part[T]) Update(c *Config, edit func(*T)) {
	value := p.Get(*c)
	edit(&value)
	p.Set(c, value)
}

func (p Part[T]) Path(c Config) string { return c.PartPath(p.name) }

// Registry is the set of parts contributed by the shell and active apps.
type Registry []Registration

func (r Registry) path(part Registration, dir string) string {
	return filepath.Join(dir, part.name, PartFile)
}
