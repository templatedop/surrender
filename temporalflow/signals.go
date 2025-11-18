package temporalflow

// Signal names used in the surrender workflow
const (
	// SignalIndexerSubmitted is sent when indexer completes data entry
	SignalIndexerSubmitted = "IndexerSubmitted"

	// SignalDESubmitted is sent when data entry is submitted
	SignalDESubmitted = "DESubmitted"

	// SignalDEReworkRequested is sent when DE data needs rework
	SignalDEReworkRequested = "DE_ReworkRequested"

	// SignalQCSubmitted is sent when QC is submitted
	SignalQCSubmitted = "QCSubmitted"

	// SignalQCReworkRequested is sent when QC validation fails
	SignalQCReworkRequested = "QC_ReworkRequested"

	// SignalApproverDecision is sent when approver makes a decision
	SignalApproverDecision = "ApproverDecision"

	// SignalCustomerConsent is sent when customer provides consent
	SignalCustomerConsent = "CustomerConsent"
)
