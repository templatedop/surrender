package temporalflow

import (
	"context"
	"errors"
	"fmt"
	"math"
	"time"

	"go.temporal.io/sdk/activity"

	"surrender/models"
)

// SurrenderActivities contains all activity implementations
type SurrenderActivities struct {
	policyRepo      PolicyRepository
	surrenderRepo   SurrenderRepository
	calculationSvc  CalculationService
	disbursementSvc DisbursementService
}

// PolicyRepository defines policy data access
type PolicyRepository interface {
	GetPolicy(policyNumber string) (*models.Policy, error)
	UpdatePolicyStatus(policyNumber string, status models.PolicyStatus) error
	UpdatePaidToDate(policyNumber string, date time.Time) error
}

// SurrenderRepository defines surrender request data access
type SurrenderRepository interface {
	SaveIndexingData(policyNumber string, data models.IndexingData) error
	GetRequest(requestID string) (*models.SurrenderRequest, error)
}

// CalculationService defines calculation operations
type CalculationService interface {
	CalculateSurrenderFactor(policy *models.Policy) (float64, error)
	CalculateEquivalentAgeFactor(policy *models.Policy) (float64, error)
}

// DisbursementService defines disbursement operations
type DisbursementService interface {
	ProcessPayment(payload *models.DisbursementPayload) (bool, error)
	GenerateSanctionOrder(quote *models.SurrenderQuote) (string, error)
	MarkForManualReview(policyNumber string, reason string) error
}

// NewSurrenderActivities creates a new activities instance
func NewSurrenderActivities(
	policyRepo PolicyRepository,
	surrenderRepo SurrenderRepository,
	calculationSvc CalculationService,
	disbursementSvc DisbursementService,
) *SurrenderActivities {
	return &SurrenderActivities{
		policyRepo:      policyRepo,
		surrenderRepo:   surrenderRepo,
		calculationSvc:  calculationSvc,
		disbursementSvc: disbursementSvc,
	}
}

// FetchPolicySummary retrieves policy details
func (a *SurrenderActivities) FetchPolicySummary(ctx context.Context, policyNumber string) (*models.Policy, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Fetching policy summary", "PolicyNumber", policyNumber)

	policy, err := a.policyRepo.GetPolicy(policyNumber)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch policy: %w", err)
	}

	return policy, nil
}

// CheckEligibility performs eligibility validation
func (a *SurrenderActivities) CheckEligibility(ctx context.Context, policy *models.Policy) (*models.EligibilityResult, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Checking eligibility", "PolicyNumber", policy.PolicyNumber)

	now := time.Now()
	policyAge := now.Sub(policy.IssueDate).Hours() / 24 / 365

	// Check 1: Policy must be at least 3 years old
	if policyAge < 3 {
		return &models.EligibilityResult{
			Eligible:     false,
			RejectReason: "Duration not met: Policy must be at least 3 years old",
		}, nil
	}

	// Check 2: Product must be eligible
	eligibleProducts := map[string]bool{
		"ENDOWMENT":  true,
		"WHOLE_LIFE": true,
		"MONEY_BACK": true,
		"YOUNG_STAR": true,
	}
	if !eligibleProducts[policy.ProductCode] {
		return &models.EligibilityResult{
			Eligible:     false,
			RejectReason: "Product not allowed for surrender",
		}, nil
	}

	// Check 3: Status validation
	if policy.Status == models.PolicyStatusTD ||
		policy.Status == models.PolicyStatusTM ||
		policy.Status == models.PolicyStatusTR {
		return &models.EligibilityResult{
			Eligible:     false,
			RejectReason: "Invalid status: Policy already terminated",
		}, nil
	}

	// Check 4: Death claim check
	if policy.HasDeathClaim {
		return &models.EligibilityResult{
			Eligible:     false,
			RejectReason: "Claim already filed: Death claim pending",
		}, nil
	}

	// Check 5: Auto-surrender check
	if policy.Status == models.PolicyStatusPAS || policy.Status == models.PolicyStatusTAS {
		return &models.EligibilityResult{
			Eligible:     false,
			RejectReason: "Auto-surrender in progress",
		}, nil
	}

	return &models.EligibilityResult{Eligible: true}, nil
}

// SaveIndexingData saves indexing information
func (a *SurrenderActivities) SaveIndexingData(ctx context.Context, policyNumber string, data models.IndexingData) error {
	logger := activity.GetLogger(ctx)
	logger.Info("Saving indexing data", "PolicyNumber", policyNumber)

	return a.surrenderRepo.SaveIndexingData(policyNumber, data)
}

// ValidateDEData validates data entry submission
func (a *SurrenderActivities) ValidateDEData(ctx context.Context, data models.DataEntryData) (bool, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Validating DE data")

	// Implement validation logic
	// For now, simple validation based on the Validated flag
	return data.Validated && len(data.Errors) == 0, nil
}

// ValidateQCData validates quality check submission
func (a *SurrenderActivities) ValidateQCData(ctx context.Context, data models.QCData) (bool, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Validating QC data")

	// Implement QC validation logic
	return data.Passed && len(data.Errors) == 0, nil
}

// FetchSurrenderQuote initializes the surrender quote
func (a *SurrenderActivities) FetchSurrenderQuote(ctx context.Context, policy *models.Policy) (*models.SurrenderQuote, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Fetching surrender quote", "PolicyNumber", policy.PolicyNumber)

	return &models.SurrenderQuote{
		PolicyNumber: policy.PolicyNumber,
		CalculatedAt: time.Now(),
	}, nil
}

// ComputePaidUpBonusAndFactor calculates surrender components
func (a *SurrenderActivities) ComputePaidUpBonusAndFactor(ctx context.Context, policy *models.Policy, quote *models.SurrenderQuote) (*models.SurrenderQuote, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Computing paid-up value, bonus, and surrender factor")

	// Calculate Paid-Up Value
	totalPremiumsPayable := float64(policy.Term) * (policy.TotalPremiumsPaid / float64(policy.PremiumPaidTerm))
	if totalPremiumsPayable > 0 {
		quote.PaidUpValue = policy.SumAssured * (policy.TotalPremiumsPaid / totalPremiumsPayable)
		quote.PaidUpValue = math.Round(quote.PaidUpValue*100) / 100
	}

	// Calculate Revisionary Bonus (if term >= 5 years)
	if policy.Term >= 5 && policy.EligibleForBonus {
		quote.RevisionaryBonus = policy.RevisionaryBonus
	}

	// Gross Surrender Value
	quote.GrossSurrenderValue = quote.PaidUpValue + quote.RevisionaryBonus

	// Calculate surrender factor
	factor, err := a.calculationSvc.CalculateSurrenderFactor(policy)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate surrender factor: %w", err)
	}
	quote.SurrenderFactor = factor

	// Apply policy-type specific factor
	if policy.Type == models.PolicyTypeYS {
		eqAgeFactor, err := a.calculationSvc.CalculateEquivalentAgeFactor(policy)
		if err != nil {
			return nil, fmt.Errorf("failed to calculate equivalent age factor: %w", err)
		}
		quote.AppliedFactor = eqAgeFactor
	} else {
		quote.AppliedFactor = factor
	}

	// Final surrender value
	quote.FinalSurrenderValue = quote.GrossSurrenderValue * quote.AppliedFactor

	return quote, nil
}

// ComputeEqualSplitForAssignees handles absolute assignment
func (a *SurrenderActivities) ComputeEqualSplitForAssignees(ctx context.Context, policy *models.Policy, quote *models.SurrenderQuote) (*models.SurrenderQuote, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Computing equal split for assignees")

	if len(policy.Assignees) == 0 {
		return nil, errors.New("no assignees found for absolute assignment")
	}

	amountPerAssignee := quote.FinalSurrenderValue / float64(len(policy.Assignees))
	quote.AssignmentSplit = make([]models.AssigneePayout, len(policy.Assignees))

	for i, assignee := range policy.Assignees {
		quote.AssignmentSplit[i] = models.AssigneePayout{
			AssigneeName: assignee.Name,
			Amount:       math.Round(amountPerAssignee*100) / 100,
		}
	}

	return quote, nil
}

// ComputeConsiderationDeduction handles conditional assignment
func (a *SurrenderActivities) ComputeConsiderationDeduction(ctx context.Context, policy *models.Policy, quote *models.SurrenderQuote) (*models.SurrenderQuote, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Computing consideration deduction")

	if len(policy.Assignees) == 0 {
		return nil, errors.New("no assignees found for conditional assignment")
	}

	totalConsideration := 0.0
	quote.AssignmentSplit = make([]models.AssigneePayout, 0)

	for _, assignee := range policy.Assignees {
		totalConsideration += assignee.Consideration
		quote.AssignmentSplit = append(quote.AssignmentSplit, models.AssigneePayout{
			AssigneeName: assignee.Name,
			Amount:       assignee.Consideration,
		})
	}

	// Balance to insured
	balance := quote.FinalSurrenderValue - totalConsideration
	if balance > 0 {
		quote.AssignmentSplit = append(quote.AssignmentSplit, models.AssigneePayout{
			AssigneeName: "Insured",
			Amount:       math.Round(balance*100) / 100,
		})
	}

	return quote, nil
}

// DeductLoanAndInterest deducts outstanding loan
func (a *SurrenderActivities) DeductLoanAndInterest(ctx context.Context, policy *models.Policy, quote *models.SurrenderQuote) (*models.SurrenderQuote, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Deducting loan and interest", "LoanAmount", policy.LoanOutstanding)

	quote.LoanDeduction = policy.LoanOutstanding
	quote.InterestDeduction = policy.LoanInterest

	return quote, nil
}

// ComputeNetPayableAmount calculates final net amount
func (a *SurrenderActivities) ComputeNetPayableAmount(ctx context.Context, quote *models.SurrenderQuote) (*models.SurrenderQuote, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Computing net payable amount")

	quote.NetPayableAmount = quote.FinalSurrenderValue - quote.LoanDeduction - quote.InterestDeduction

	// Ensure not negative
	if quote.NetPayableAmount < 0 {
		quote.NetPayableAmount = 0
	}

	return quote, nil
}

// StopPremiumRecovery stops premium collection
func (a *SurrenderActivities) StopPremiumRecovery(ctx context.Context, policyNumber string) error {
	logger := activity.GetLogger(ctx)
	logger.Info("Stopping premium recovery", "PolicyNumber", policyNumber)

	// Integration with premium collection system
	// Placeholder implementation
	return nil
}

// UpdatePaidToDateToMonthEnd updates PTD to month-end
func (a *SurrenderActivities) UpdatePaidToDateToMonthEnd(ctx context.Context, policyNumber string) error {
	logger := activity.GetLogger(ctx)
	logger.Info("Updating paid to date to month-end", "PolicyNumber", policyNumber)

	now := time.Now()
	monthEnd := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location())

	return a.policyRepo.UpdatePaidToDate(policyNumber, monthEnd)
}

// PrepareDisbursementPayload creates payment payload
func (a *SurrenderActivities) PrepareDisbursementPayload(ctx context.Context, policy *models.Policy, quote *models.SurrenderQuote) (*models.DisbursementPayload, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Preparing disbursement payload")

	payload := &models.DisbursementPayload{
		PolicyNumber: policy.PolicyNumber,
		Amount:       quote.NetPayableAmount,
		PaymentMode:  "NEFT",
	}

	return payload, nil
}

// TriggerDisbursementAPI processes the payment
func (a *SurrenderActivities) TriggerDisbursementAPI(ctx context.Context, payload *models.DisbursementPayload) (bool, error) {
	logger := activity.GetLogger(ctx)
	logger.Info("Triggering disbursement API", "Amount", payload.Amount)

	success, err := a.disbursementSvc.ProcessPayment(payload)
	if err != nil {
		return false, fmt.Errorf("disbursement API failed: %w", err)
	}

	return success, nil
}

// MarkForManualIntervention flags policy for manual review
func (a *SurrenderActivities) MarkForManualIntervention(ctx context.Context, policyNumber string, reason string) error {
	logger := activity.GetLogger(ctx)
	logger.Info("Marking for manual intervention", "PolicyNumber", policyNumber, "Reason", reason)

	return a.disbursementSvc.MarkForManualReview(policyNumber, reason)
}

// UpdatePolicyStatusPaid updates policy to paid status
func (a *SurrenderActivities) UpdatePolicyStatusPaid(ctx context.Context, policyNumber string) error {
	logger := activity.GetLogger(ctx)
	logger.Info("Updating policy status to paid", "PolicyNumber", policyNumber)

	return a.policyRepo.UpdatePolicyStatus(policyNumber, models.PolicyStatusTR)
}
