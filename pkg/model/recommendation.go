package model

import "time"

type Confidence string

const (
	ConfidenceNone   Confidence = "none"
	ConfidenceLow    Confidence = "low"
	ConfidenceMedium Confidence = "medium"
	ConfidenceHigh   Confidence = "high"
)

type Risk string

const (
	RiskLow    Risk = "LOW"
	RiskMedium Risk = "MEDIUM"
	RiskHigh   Risk = "HIGH"
)

type Classification string

const (
	ClassCPUBound         Classification = "cpu-bound"
	ClassMemoryBound      Classification = "memory-bound"
	ClassIOBound          Classification = "io-bound"
	ClassBursty           Classification = "bursty"
	ClassLatencySensitive Classification = "latency-sensitive"
	ClassIdle             Classification = "idle"
	ClassOverprovisioned  Classification = "overprovisioned"
	ClassUnderprovisioned Classification = "underprovisioned"
	ClassInsufficientData Classification = "insufficient-data"
	ClassStable           Classification = "stable"
)

type Observation struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type ResourceRecommendation struct {
	CurrentRequest     *int64 `json:"currentRequest,omitempty"`
	RecommendedRequest *int64 `json:"recommendedRequest,omitempty"`
	CurrentLimit       *int64 `json:"currentLimit,omitempty"`
	RecommendedLimit   *int64 `json:"recommendedLimit,omitempty"`
	Unit               string `json:"unit"`
}

type Recommendation struct {
	Workload         ObjectRef              `json:"workload"`
	Container        string                 `json:"container"`
	CPU              ResourceRecommendation `json:"cpu"`
	Memory           ResourceRecommendation `json:"memory"`
	EstimatedCPUSave int64                  `json:"estimatedCPUSaveMillis"`
	EstimatedMemSave int64                  `json:"estimatedMemorySaveBytes"`
	Confidence       Confidence             `json:"confidence"`
	Risk             Risk                   `json:"risk"`
	Classifications  []Classification       `json:"classifications"`
	Observations     []Observation          `json:"observations"`
	RiskFactors      []string               `json:"riskFactors"`
	WithheldReasons  []string               `json:"withheldReasons,omitempty"`
	Window           time.Duration          `json:"window"`
	SampleCount      int                    `json:"sampleCount"`
	Withheld         bool                   `json:"withheld"`
	Coverage         *Coverage              `json:"coverage,omitempty"`
	SavingsNotes     []string               `json:"savingsNotes,omitempty"`
}

type WasteReport struct {
	RequestedCPUMillis     int64    `json:"requestedCPUMillis"`
	RecommendedCPUMillis   int64    `json:"recommendedCPUMillis"`
	RequestedMemoryBytes   int64    `json:"requestedMemoryBytes"`
	RecommendedMemoryBytes int64    `json:"recommendedMemoryBytes"`
	ReclaimableCPUMillis   int64    `json:"reclaimableCPUMillis"`
	ReclaimableMemoryBytes int64    `json:"reclaimableMemoryBytes"`
	EstimatedHourlyUSD     *float64 `json:"estimatedHourlyUSD,omitempty"`
	PricingProvided        bool     `json:"pricingProvided"`
	Notes                  []string `json:"notes"`
}

type DoctorFinding struct {
	Name    string `json:"name"`
	OK      bool   `json:"ok"`
	Detail  string `json:"detail"`
	Warning bool   `json:"warning,omitempty"`
}

type DoctorReport struct {
	Findings []DoctorFinding `json:"findings"`
}
