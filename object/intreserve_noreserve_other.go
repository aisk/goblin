//go:build unix && !linux

package object

// Outside Linux a PROT_NONE mapping is not counted against overcommit anyway.
const mapNoReserve = 0
