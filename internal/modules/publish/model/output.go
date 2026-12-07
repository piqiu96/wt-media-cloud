package model

type OutputOccupancy struct {
	OutputID   int64
	Hard       bool
	BatchID    uint64
	BatchName  string
	OperatorID int64
}
