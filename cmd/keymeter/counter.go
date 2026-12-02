package main

import "math"

type key struct {
	device                 uintptr
	scan, prefix, fallback uint16
}

type counter struct {
	total uint64
	down  map[key]struct{}
}

func (c *counter) input(k key, released bool) bool {
	if released {
		delete(c.down, k)
		return false
	}
	if _, held := c.down[k]; held {
		return false
	}
	c.down[k] = struct{}{}
	if c.total == math.MaxUint64 {
		return false
	}
	c.total++
	return true
}

func (c *counter) removeDevice(device uintptr) {
	for k := range c.down {
		if k.device == device {
			delete(c.down, k)
		}
	}
}
