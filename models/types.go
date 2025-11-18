package models

import "time"

// PolicyStatus represents the various states a policy can be in
type PolicyStatus string

const (
	PolicyStatusAP  PolicyStatus = "AP"  // Active Premium
	PolicyStatusAN  PolicyStatus = "AN"  // Active Non-Premium
	PolicyStatusAL  PolicyStatus = "AL"  // Lapsed
	PolicyStatusIL  PolicyStatus = "IL"  // Inactive Lapsed
	PolicyStatusVL  PolicyStatus = "VL"  // Void Lapsed
	PolicyStatusTD  PolicyStatus = "TD"  // Terminated Death
	PolicyStatusTM  PolicyStatus = "TM"  // Terminated Maturity
	PolicyStatusTR  PolicyStatus = "TR"  // Terminated Surrender
	PolicyStatusPAS PolicyStatus = "PAS" // Paid-up Auto Surrender
	PolicyStatusTAS PolicyStatus = "TAS" // Terminated Auto Surrender
)

// PolicyType represents different types of insurance policies
type PolicyType string

const (
	PolicyTypeYS       PolicyType = "YS"       // Young Star
	PolicyTypeStandard PolicyType = "Standard" // Standard Policy
)

// AssignmentType represents the type of policy assignment
type AssignmentType string

const (
	AssignmentTypeNone        AssignmentType = "NONE"
	AssignmentTypeAbsolute    AssignmentType = "ABSOLUTE"
	AssignmentTypeConditional AssignmentType = "CONDITIONAL"
)

// Policy represents an insurance policy
type Policy struct {
	PolicyNumber       string
	Status             PolicyStatus
	Type               PolicyType
	ProductCode        string
	IssueDate          time.Time
	PaidToDate         time.Time
	Term               int // in years
	SumAssured         float64
	PremiumPaidTerm    int
	TotalPremiumsPaid  float64
	HasDeathClaim      bool
	AssignmentType     AssignmentType
	Assignees          []Assignee
	LoanOutstanding    float64
	LoanInterest       float64
	EligibleForBonus   bool
	RevisionaryBonus   float64
}

// Assignee represents a policy assignee
type Assignee struct {
	Name          string
	Consideration float64 // For conditional assignment
}

// SurrenderRequest represents a customer's surrender request
type SurrenderRequest struct {
	RequestID      string
	PolicyNumber   string
	RequestDate    time.Time
	CustomerName   string
	IndexingData   *IndexingData
	DEData         *DataEntryData
	QCData         *QCData
	ApprovalStatus *ApprovalStatus
	ConsentStatus  *ConsentStatus
}

// IndexingData contains data entered during indexing phase
type IndexingData struct {
	SubmittedAt time.Time
	SubmittedBy string
	PolicyData  map[string]interface{}
}

// DataEntryData contains data entered during DE phase
type DataEntryData struct {
	SubmittedAt time.Time
	SubmittedBy string
	Validated   bool
	Errors      []string
}

// QCData contains quality check data
type QCData struct {
	SubmittedAt time.Time
	SubmittedBy string
	Passed      bool
	Errors      []string
}

// ApprovalStatus represents the approval decision
type ApprovalStatus struct {
	ApprovedAt time.Time
	ApprovedBy string
	Approved   bool
	Remarks    string
}

// ConsentStatus represents customer consent
type ConsentStatus struct {
	ReceivedAt     time.Time
	ConsentGiven   bool
	ConsentChannel string
}

// SurrenderQuote represents the calculated surrender value
type SurrenderQuote struct {
	PolicyNumber          string
	PaidUpValue           float64
	RevisionaryBonus      float64
	GrossSurrenderValue   float64
	SurrenderFactor       float64
	AppliedFactor         float64
	FinalSurrenderValue   float64
	LoanDeduction         float64
	InterestDeduction     float64
	NetPayableAmount      float64
	AssignmentSplit       []AssigneePayout
	CalculatedAt          time.Time
}

// AssigneePayout represents payout split for assignees
type AssigneePayout struct {
	AssigneeName string
	Amount       float64
}

// EligibilityResult represents eligibility check outcome
type EligibilityResult struct {
	Eligible     bool
	RejectReason string
}

// DisbursementPayload represents payment information
type DisbursementPayload struct {
	PolicyNumber    string
	BeneficiaryName string
	Amount          float64
	AccountNumber   string
	IFSCCode        string
	PaymentMode     string
}

// SurrenderOutcome represents the final result
type SurrenderOutcome struct {
	Success          bool
	PaymentCompleted bool
	SanctionOrderID  string
	CompletedAt      time.Time
	ErrorMessage     string
}
