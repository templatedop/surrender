package examples

import (
	"fmt"
	"time"

	"surrender/models"
	"surrender/regularflow"
)

// MockPolicyRepository is a mock implementation for demonstration
type MockPolicyRepository struct{}

func (m *MockPolicyRepository) GetPolicy(policyNumber string) (*models.Policy, error) {
	return &models.Policy{
		PolicyNumber:      policyNumber,
		Status:            models.PolicyStatusAP,
		Type:              models.PolicyTypeStandard,
		ProductCode:       "ENDOWMENT",
		IssueDate:         time.Now().AddDate(-5, 0, 0), // 5 years old
		PaidToDate:        time.Now(),
		Term:              20,
		SumAssured:        500000,
		PremiumPaidTerm:   5,
		TotalPremiumsPaid: 100000,
		HasDeathClaim:     false,
		AssignmentType:    models.AssignmentTypeNone,
		LoanOutstanding:   0,
		LoanInterest:      0,
		EligibleForBonus:  true,
		RevisionaryBonus:  25000,
	}, nil
}

func (m *MockPolicyRepository) UpdatePolicyStatus(policyNumber string, status models.PolicyStatus) error {
	fmt.Printf("Updated policy %s status to %s\n", policyNumber, status)
	return nil
}

func (m *MockPolicyRepository) UpdatePaidToDate(policyNumber string, date time.Time) error {
	fmt.Printf("Updated policy %s PTD to %s\n", policyNumber, date.Format("2006-01-02"))
	return nil
}

// MockSurrenderRepository is a mock implementation
type MockSurrenderRepository struct{}

func (m *MockSurrenderRepository) SaveRequest(req *models.SurrenderRequest) error {
	return nil
}

func (m *MockSurrenderRepository) GetRequest(requestID string) (*models.SurrenderRequest, error) {
	return nil, nil
}

func (m *MockSurrenderRepository) UpdateRequest(req *models.SurrenderRequest) error {
	return nil
}

// MockCalculationService is a mock implementation
type MockCalculationService struct{}

func (m *MockCalculationService) CalculateSurrenderFactor(policy *models.Policy) (float64, error) {
	// Simple factor based on policy age
	now := time.Now()
	policyAge := now.Sub(policy.IssueDate).Hours() / 24 / 365

	switch {
	case policyAge < 3:
		return 0.30, nil
	case policyAge < 5:
		return 0.50, nil
	case policyAge < 7:
		return 0.70, nil
	default:
		return 0.90, nil
	}
}

func (m *MockCalculationService) CalculateEquivalentAgeFactor(policy *models.Policy) (float64, error) {
	return 0.85, nil
}

// MockDisbursementService is a mock implementation
type MockDisbursementService struct{}

func (m *MockDisbursementService) ProcessPayment(payload *models.DisbursementPayload) error {
	fmt.Printf("Processing payment of %.2f for policy %s\n", payload.Amount, payload.PolicyNumber)
	return nil
}

func (m *MockDisbursementService) GenerateSanctionOrder(quote *models.SurrenderQuote) (string, error) {
	sanctionID := fmt.Sprintf("SO-%s-%d", quote.PolicyNumber, time.Now().Unix())
	fmt.Printf("Generated sanction order: %s\n", sanctionID)
	return sanctionID, nil
}

// RunRegularFlowExample demonstrates the regular flow usage
func RunRegularFlowExample() {
	fmt.Println("=== Regular Flow Example ===")

	// Create service with mock dependencies
	service := regularflow.NewSurrenderService(
		&MockPolicyRepository{},
		&MockSurrenderRepository{},
		&MockCalculationService{},
		&MockDisbursementService{},
	)

	// Create surrender request
	request := &models.SurrenderRequest{
		RequestID:    "REQ-001",
		PolicyNumber: "POL-123456",
		RequestDate:  time.Now(),
		CustomerName: "John Doe",
		ApprovalStatus: &models.ApprovalStatus{
			ApprovedAt: time.Now(),
			ApprovedBy: "Manager-1",
			Approved:   true,
			Remarks:    "Approved for surrender",
		},
		ConsentStatus: &models.ConsentStatus{
			ReceivedAt:     time.Now(),
			ConsentGiven:   true,
			ConsentChannel: "Email",
		},
	}

	// Process surrender
	outcome, err := service.ProcessSurrenderRequest(request)
	if err != nil {
		fmt.Printf("Error processing surrender: %v\n", err)
		return
	}

	// Print result
	if outcome.Success {
		fmt.Printf("✓ Surrender completed successfully!\n")
		fmt.Printf("  Sanction Order: %s\n", outcome.SanctionOrderID)
		fmt.Printf("  Completed At: %s\n", outcome.CompletedAt.Format("2006-01-02 15:04:05"))
	} else {
		fmt.Printf("✗ Surrender failed: %s\n", outcome.ErrorMessage)
	}
}
