package regularflow

import (
	"errors"
	"fmt"
	"math"
	"time"

	"surrender/models"
)

// SurrenderService handles the regular flow surrender process
type SurrenderService struct {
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
	SaveRequest(req *models.SurrenderRequest) error
	GetRequest(requestID string) (*models.SurrenderRequest, error)
	UpdateRequest(req *models.SurrenderRequest) error
}

// CalculationService defines calculation operations
type CalculationService interface {
	CalculateSurrenderFactor(policy *models.Policy) (float64, error)
	CalculateEquivalentAgeFactor(policy *models.Policy) (float64, error)
}

// DisbursementService defines disbursement operations
type DisbursementService interface {
	ProcessPayment(payload *models.DisbursementPayload) error
	GenerateSanctionOrder(quote *models.SurrenderQuote) (string, error)
}

// NewSurrenderService creates a new surrender service
func NewSurrenderService(
	policyRepo PolicyRepository,
	surrenderRepo SurrenderRepository,
	calculationSvc CalculationService,
	disbursementSvc DisbursementService,
) *SurrenderService {
	return &SurrenderService{
		policyRepo:      policyRepo,
		surrenderRepo:   surrenderRepo,
		calculationSvc:  calculationSvc,
		disbursementSvc: disbursementSvc,
	}
}

// ProcessSurrenderRequest is the main entry point for surrender processing
func (s *SurrenderService) ProcessSurrenderRequest(request *models.SurrenderRequest) (*models.SurrenderOutcome, error) {
	// Step 1: Fetch policy details
	policy, err := s.policyRepo.GetPolicy(request.PolicyNumber)
	if err != nil {
		return nil, fmt.Errorf("failed to fetch policy: %w", err)
	}

	// Step 2: Core Eligibility Check
	eligibility := s.checkEligibility(policy)
	if !eligibility.Eligible {
		return &models.SurrenderOutcome{
			Success:      false,
			ErrorMessage: eligibility.RejectReason,
		}, nil
	}

	// Step 3: Policy Status Check
	if err := s.checkPolicyStatus(policy); err != nil {
		return &models.SurrenderOutcome{
			Success:      false,
			ErrorMessage: err.Error(),
		}, nil
	}

	// Step 4: Calculate Surrender Value
	quote, err := s.calculateSurrenderValue(policy)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate surrender value: %w", err)
	}

	// Step 5: Handle Assignment
	quote, err = s.handleAssignment(policy, quote)
	if err != nil {
		return nil, fmt.Errorf("failed to handle assignment: %w", err)
	}

	// Step 6: Deduct Loan
	quote = s.deductLoan(policy, quote)

	// Step 7: Wait for Approval (simulated - in real system this would be async)
	if request.ApprovalStatus == nil || !request.ApprovalStatus.Approved {
		return &models.SurrenderOutcome{
			Success:      false,
			ErrorMessage: "Request not approved or approval pending",
		}, nil
	}

	// Step 8: Check Customer Consent
	if request.ConsentStatus == nil || !request.ConsentStatus.ConsentGiven {
		return &models.SurrenderOutcome{
			Success:      false,
			ErrorMessage: "Customer consent not received",
		}, nil
	}

	// Step 9: Pre-Disbursement Processing
	if err := s.preDisbursementProcess(policy); err != nil {
		return nil, fmt.Errorf("pre-disbursement process failed: %w", err)
	}

	// Step 10: Generate Sanction Order
	sanctionOrderID, err := s.disbursementSvc.GenerateSanctionOrder(quote)
	if err != nil {
		return nil, fmt.Errorf("failed to generate sanction order: %w", err)
	}

	// Step 11: Release Payment
	payload := &models.DisbursementPayload{
		PolicyNumber:    policy.PolicyNumber,
		BeneficiaryName: request.CustomerName,
		Amount:          quote.NetPayableAmount,
		PaymentMode:     "NEFT",
	}

	if err := s.disbursementSvc.ProcessPayment(payload); err != nil {
		return nil, fmt.Errorf("payment processing failed: %w", err)
	}

	// Step 12: Update Policy Status
	if err := s.policyRepo.UpdatePolicyStatus(policy.PolicyNumber, models.PolicyStatusTR); err != nil {
		return nil, fmt.Errorf("failed to update policy status: %w", err)
	}

	return &models.SurrenderOutcome{
		Success:          true,
		PaymentCompleted: true,
		SanctionOrderID:  sanctionOrderID,
		CompletedAt:      time.Now(),
	}, nil
}

// checkEligibility performs core eligibility checks
func (s *SurrenderService) checkEligibility(policy *models.Policy) *models.EligibilityResult {
	now := time.Now()
	policyAge := now.Sub(policy.IssueDate).Hours() / 24 / 365

	// Check 1: Policy must be at least 3 years old
	if policyAge < 3 {
		return &models.EligibilityResult{
			Eligible:     false,
			RejectReason: "Reject: Minimum 3 years not completed",
		}
	}

	// Check 2: Product must be eligible for surrender
	eligibleProducts := map[string]bool{
		"ENDOWMENT":   true,
		"WHOLE_LIFE":  true,
		"MONEY_BACK":  true,
		"YOUNG_STAR":  true,
	}
	if !eligibleProducts[policy.ProductCode] {
		return &models.EligibilityResult{
			Eligible:     false,
			RejectReason: "Reject: Not eligible for surrender",
		}
	}

	// Check 3: Status must be eligible
	if policy.Status == models.PolicyStatusTD ||
		policy.Status == models.PolicyStatusTM ||
		policy.Status == models.PolicyStatusTR {
		return &models.EligibilityResult{
			Eligible:     false,
			RejectReason: "Reject: Invalid status",
		}
	}

	// Check 4: No death claim should be pending
	if policy.HasDeathClaim {
		return &models.EligibilityResult{
			Eligible:     false,
			RejectReason: "Reject: Claim already initiated",
		}
	}

	// Check 5: Not in auto-surrender status
	if policy.Status == models.PolicyStatusPAS ||
		policy.Status == models.PolicyStatusTAS {
		return &models.EligibilityResult{
			Eligible:     false,
			RejectReason: "Reject: Auto-surrender in progress",
		}
	}

	return &models.EligibilityResult{
		Eligible: true,
	}
}

// checkPolicyStatus validates policy status for surrender
func (s *SurrenderService) checkPolicyStatus(policy *models.Policy) error {
	// Only AP and AN statuses can proceed
	if policy.Status != models.PolicyStatusAP &&
		policy.Status != models.PolicyStatusAN {
		// Lapsed policies must be revived first
		if policy.Status == models.PolicyStatusAL ||
			policy.Status == models.PolicyStatusIL ||
			policy.Status == models.PolicyStatusVL {
			return errors.New("Reject: Policy must be revived separately")
		}
		// Terminated policies cannot be surrendered
		if policy.Status == models.PolicyStatusTD ||
			policy.Status == models.PolicyStatusTM ||
			policy.Status == models.PolicyStatusTR {
			return errors.New("Reject: Policy must be revived separately")
		}
		// Auto-surrender in progress
		if policy.Status == models.PolicyStatusPAS ||
			policy.Status == models.PolicyStatusTAS {
			return errors.New("Reject: Policy must be revived separately")
		}
	}
	return nil
}

// calculateSurrenderValue computes the surrender value
func (s *SurrenderService) calculateSurrenderValue(policy *models.Policy) (*models.SurrenderQuote, error) {
	quote := &models.SurrenderQuote{
		PolicyNumber: policy.PolicyNumber,
		CalculatedAt: time.Now(),
	}

	// Step 1: Calculate Paid-Up Value
	quote.PaidUpValue = s.calculatePaidUpValue(policy)

	// Step 2: Calculate Revisionary Bonus (if policy term >= 5 years)
	if policy.Term >= 5 {
		quote.RevisionaryBonus = s.calculateRevisionaryBonus(policy)
	} else {
		quote.RevisionaryBonus = 0
	}

	// Step 3: Gross Surrender Value = PUV + Bonus
	quote.GrossSurrenderValue = quote.PaidUpValue + quote.RevisionaryBonus

	// Step 4: Apply Surrender Factor
	factor, err := s.calculationSvc.CalculateSurrenderFactor(policy)
	if err != nil {
		return nil, fmt.Errorf("failed to calculate surrender factor: %w", err)
	}
	quote.SurrenderFactor = factor

	// Step 5: Apply policy type specific factor
	if policy.Type == models.PolicyTypeYS {
		// Apply Equivalent Age Factor for Young Star policies
		eqAgeFactor, err := s.calculationSvc.CalculateEquivalentAgeFactor(policy)
		if err != nil {
			return nil, fmt.Errorf("failed to calculate equivalent age factor: %w", err)
		}
		quote.AppliedFactor = eqAgeFactor
	} else {
		// Apply Standard Factor
		quote.AppliedFactor = factor
	}

	// Step 6: Calculate Final Surrender Value
	quote.FinalSurrenderValue = quote.GrossSurrenderValue * quote.AppliedFactor

	return quote, nil
}

// calculatePaidUpValue calculates the paid-up value of the policy
func (s *SurrenderService) calculatePaidUpValue(policy *models.Policy) float64 {
	// PUV = Sum Assured * (Premiums Paid / Total Premiums Payable)
	totalPremiumsPayable := float64(policy.Term) * (policy.TotalPremiumsPaid / float64(policy.PremiumPaidTerm))
	if totalPremiumsPayable == 0 {
		return 0
	}
	puv := policy.SumAssured * (policy.TotalPremiumsPaid / totalPremiumsPayable)
	return math.Round(puv*100) / 100
}

// calculateRevisionaryBonus calculates the revisionary bonus
func (s *SurrenderService) calculateRevisionaryBonus(policy *models.Policy) float64 {
	// Simplified calculation - in real system this would be more complex
	if policy.EligibleForBonus {
		return policy.RevisionaryBonus
	}
	return 0
}

// handleAssignment handles policy assignment splitting
func (s *SurrenderService) handleAssignment(policy *models.Policy, quote *models.SurrenderQuote) (*models.SurrenderQuote, error) {
	switch policy.AssignmentType {
	case models.AssignmentTypeAbsolute:
		// Split payout equally among assignees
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

	case models.AssignmentTypeConditional:
		// Pay consideration to assignee, balance to insured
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
		// Balance goes to the insured
		balance := quote.FinalSurrenderValue - totalConsideration
		if balance > 0 {
			quote.AssignmentSplit = append(quote.AssignmentSplit, models.AssigneePayout{
				AssigneeName: "Insured",
				Amount:       math.Round(balance*100) / 100,
			})
		}

	case models.AssignmentTypeNone:
		// No assignment, entire amount to policy holder
		quote.AssignmentSplit = []models.AssigneePayout{
			{
				AssigneeName: "Policy Holder",
				Amount:       quote.FinalSurrenderValue,
			},
		}
	}

	return quote, nil
}

// deductLoan deducts outstanding loan and interest
func (s *SurrenderService) deductLoan(policy *models.Policy, quote *models.SurrenderQuote) *models.SurrenderQuote {
	if policy.LoanOutstanding > 0 {
		quote.LoanDeduction = policy.LoanOutstanding
		quote.InterestDeduction = policy.LoanInterest
		quote.NetPayableAmount = quote.FinalSurrenderValue - quote.LoanDeduction - quote.InterestDeduction
	} else {
		quote.LoanDeduction = 0
		quote.InterestDeduction = 0
		quote.NetPayableAmount = quote.FinalSurrenderValue
	}

	// Ensure net payable is not negative
	if quote.NetPayableAmount < 0 {
		quote.NetPayableAmount = 0
	}

	return quote
}

// preDisbursementProcess handles pre-disbursement activities
func (s *SurrenderService) preDisbursementProcess(policy *models.Policy) error {
	// Step 1: Stop Premium Recovery
	// This would integrate with premium collection system
	// For now, we just log it
	fmt.Printf("Stopping premium recovery for policy: %s\n", policy.PolicyNumber)

	// Step 2: Update PTD (Paid To Date) to month-end
	now := time.Now()
	monthEnd := time.Date(now.Year(), now.Month()+1, 0, 0, 0, 0, 0, now.Location())
	if err := s.policyRepo.UpdatePaidToDate(policy.PolicyNumber, monthEnd); err != nil {
		return fmt.Errorf("failed to update paid to date: %w", err)
	}

	return nil
}
