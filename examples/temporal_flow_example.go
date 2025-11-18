package examples

import (
	"context"
	"fmt"
	"log"
	"time"

	"go.temporal.io/sdk/client"

	"surrender/models"
	"surrender/temporalflow"
)

// RunTemporalFlowExample demonstrates the Temporal workflow usage
func RunTemporalFlowExample() {
	fmt.Println("=== Temporal Flow Example ===")

	// Create Temporal client
	c, err := client.Dial(client.Options{
		HostPort: "localhost:7233",
	})
	if err != nil {
		log.Fatalf("Unable to create Temporal client: %v", err)
	}
	defer c.Close()

	// Create surrender client
	surrenderClient := temporalflow.NewSurrenderClient(c)

	ctx := context.Background()
	policyNumber := "POL-789012"

	// Step 1: Start the workflow
	fmt.Println("\n1. Starting surrender workflow...")
	workflowRun, err := surrenderClient.StartSurrenderWorkflow(ctx, policyNumber)
	if err != nil {
		log.Fatalf("Failed to start workflow: %v", err)
	}
	workflowID := workflowRun.GetID()
	fmt.Printf("   Workflow started: %s\n", workflowID)

	// Step 2: Send indexer submission
	fmt.Println("\n2. Sending indexer submission...")
	time.Sleep(1 * time.Second)
	indexingData := models.IndexingData{
		SubmittedAt: time.Now(),
		SubmittedBy: "Indexer-01",
		PolicyData: map[string]interface{}{
			"verified": true,
		},
	}
	if err := surrenderClient.SendIndexerSubmitted(ctx, workflowID, indexingData); err != nil {
		log.Fatalf("Failed to send indexer signal: %v", err)
	}
	fmt.Println("   Indexer submission sent ✓")

	// Step 3: Send data entry submission
	fmt.Println("\n3. Sending data entry submission...")
	time.Sleep(1 * time.Second)
	deData := models.DataEntryData{
		SubmittedAt: time.Now(),
		SubmittedBy: "DE-01",
		Validated:   true,
		Errors:      []string{},
	}
	if err := surrenderClient.SendDESubmitted(ctx, workflowID, deData); err != nil {
		log.Fatalf("Failed to send DE signal: %v", err)
	}
	fmt.Println("   Data entry submission sent ✓")

	// Step 4: Send QC submission
	fmt.Println("\n4. Sending QC submission...")
	time.Sleep(1 * time.Second)
	qcData := models.QCData{
		SubmittedAt: time.Now(),
		SubmittedBy: "QC-01",
		Passed:      true,
		Errors:      []string{},
	}
	if err := surrenderClient.SendQCSubmitted(ctx, workflowID, qcData); err != nil {
		log.Fatalf("Failed to send QC signal: %v", err)
	}
	fmt.Println("   QC submission sent ✓")

	// Step 5: Send approver decision
	fmt.Println("\n5. Sending approver decision...")
	time.Sleep(1 * time.Second)
	approvalStatus := models.ApprovalStatus{
		ApprovedAt: time.Now(),
		ApprovedBy: "Manager-01",
		Approved:   true,
		Remarks:    "All checks passed, approved for surrender",
	}
	if err := surrenderClient.SendApproverDecision(ctx, workflowID, approvalStatus); err != nil {
		log.Fatalf("Failed to send approval signal: %v", err)
	}
	fmt.Println("   Approver decision sent ✓")

	// Step 6: Send customer consent
	fmt.Println("\n6. Sending customer consent...")
	time.Sleep(1 * time.Second)
	consentStatus := models.ConsentStatus{
		ReceivedAt:     time.Now(),
		ConsentGiven:   true,
		ConsentChannel: "Email",
	}
	if err := surrenderClient.SendCustomerConsent(ctx, workflowID, consentStatus); err != nil {
		log.Fatalf("Failed to send consent signal: %v", err)
	}
	fmt.Println("   Customer consent sent ✓")

	// Step 7: Wait for workflow completion
	fmt.Println("\n7. Waiting for workflow completion...")
	outcome, err := surrenderClient.GetWorkflowResult(ctx, workflowRun)
	if err != nil {
		log.Fatalf("Workflow failed: %v", err)
	}

	// Print result
	fmt.Println("\n=== Workflow Result ===")
	if outcome.Success {
		fmt.Printf("✓ Surrender completed successfully!\n")
		fmt.Printf("  Payment Completed: %v\n", outcome.PaymentCompleted)
		fmt.Printf("  Sanction Order: %s\n", outcome.SanctionOrderID)
		fmt.Printf("  Completed At: %s\n", outcome.CompletedAt.Format("2006-01-02 15:04:05"))
	} else {
		fmt.Printf("✗ Surrender failed: %s\n", outcome.ErrorMessage)
	}
}

// RunTemporalWorkerExample shows how to start a worker
func RunTemporalWorkerExample() {
	fmt.Println("=== Starting Temporal Worker ===")

	// Create Temporal client
	c, err := client.Dial(client.Options{
		HostPort: "localhost:7233",
	})
	if err != nil {
		log.Fatalf("Unable to create Temporal client: %v", err)
	}
	defer c.Close()

	// Create activities with mock dependencies
	activities := temporalflow.NewSurrenderActivities(
		&MockPolicyRepository{},
		&MockTemporalSurrenderRepository{},
		&MockCalculationService{},
		&MockTemporalDisbursementService{},
	)

	// Start worker
	if err := temporalflow.StartWorker(c, activities); err != nil {
		log.Fatalf("Worker failed: %v", err)
	}
}

// MockTemporalSurrenderRepository for Temporal flow
type MockTemporalSurrenderRepository struct{}

func (m *MockTemporalSurrenderRepository) SaveIndexingData(policyNumber string, data models.IndexingData) error {
	fmt.Printf("Saved indexing data for policy %s\n", policyNumber)
	return nil
}

func (m *MockTemporalSurrenderRepository) GetRequest(requestID string) (*models.SurrenderRequest, error) {
	return nil, nil
}

// MockTemporalDisbursementService for Temporal flow
type MockTemporalDisbursementService struct{}

func (m *MockTemporalDisbursementService) ProcessPayment(payload *models.DisbursementPayload) (bool, error) {
	fmt.Printf("Processing payment of %.2f for policy %s\n", payload.Amount, payload.PolicyNumber)
	return true, nil
}

func (m *MockTemporalDisbursementService) GenerateSanctionOrder(quote *models.SurrenderQuote) (string, error) {
	sanctionID := fmt.Sprintf("SO-%s-%d", quote.PolicyNumber, time.Now().Unix())
	fmt.Printf("Generated sanction order: %s\n", sanctionID)
	return sanctionID, nil
}

func (m *MockTemporalDisbursementService) MarkForManualReview(policyNumber string, reason string) error {
	fmt.Printf("Marked policy %s for manual review: %s\n", policyNumber, reason)
	return nil
}
