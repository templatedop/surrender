package temporalflow

import (
	"log"

	"go.temporal.io/sdk/client"
	"go.temporal.io/sdk/worker"
)

// StartWorker initializes and starts the Temporal worker
func StartWorker(
	temporalClient client.Client,
	activities *SurrenderActivities,
) error {
	// Create worker for the surrender task queue
	w := worker.New(temporalClient, "surrender-task-queue", worker.Options{})

	// Register workflow
	w.RegisterWorkflow(SurrenderWorkflow)

	// Register all activities
	w.RegisterActivity(activities.FetchPolicySummary)
	w.RegisterActivity(activities.CheckEligibility)
	w.RegisterActivity(activities.SaveIndexingData)
	w.RegisterActivity(activities.ValidateDEData)
	w.RegisterActivity(activities.ValidateQCData)
	w.RegisterActivity(activities.FetchSurrenderQuote)
	w.RegisterActivity(activities.ComputePaidUpBonusAndFactor)
	w.RegisterActivity(activities.ComputeEqualSplitForAssignees)
	w.RegisterActivity(activities.ComputeConsiderationDeduction)
	w.RegisterActivity(activities.DeductLoanAndInterest)
	w.RegisterActivity(activities.ComputeNetPayableAmount)
	w.RegisterActivity(activities.StopPremiumRecovery)
	w.RegisterActivity(activities.UpdatePaidToDateToMonthEnd)
	w.RegisterActivity(activities.PrepareDisbursementPayload)
	w.RegisterActivity(activities.TriggerDisbursementAPI)
	w.RegisterActivity(activities.MarkForManualIntervention)
	w.RegisterActivity(activities.UpdatePolicyStatusPaid)

	// Start listening to the task queue
	log.Println("Starting Temporal worker for surrender workflow...")
	err := w.Run(worker.InterruptCh())
	if err != nil {
		log.Fatalln("Unable to start worker", err)
		return err
	}

	return nil
}
