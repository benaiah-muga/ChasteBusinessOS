package capability

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"
	"unicode"

	"golang.org/x/text/cases"
	"golang.org/x/text/language"

	"github.com/benaiah-muga/ChasteBusinessOS/apps/api/internal/authbridge"
	"github.com/benaiah-muga/ChasteBusinessOS/apps/api/internal/crm"
	"github.com/benaiah-muga/ChasteBusinessOS/apps/api/internal/dbx"
	"github.com/benaiah-muga/ChasteBusinessOS/apps/api/internal/ledger"
	"github.com/jackc/pgx/v5"
)

const (
	createCustomerCapabilityID              = "crm.createCustomer"
	saveCustomerViewCapabilityID            = "crm.saveCustomerView"
	restoreCustomerViewCapabilityID         = "crm.restoreCustomerView"
	deactivateCustomerCapabilityID          = "crm.deactivateCustomer"
	mergeCustomersCapabilityID              = "crm.mergeCustomers"
	restoreCustomerMergeCapabilityID        = "crm.restoreCustomerMerge"
	importCustomersCapabilityID             = "crm.importCustomers"
	undoCustomerImportCapabilityID          = "crm.undoCustomerImport"
	restoreImportedCustomersCapabilityID    = "crm.restoreImportedCustomers"
	updateCustomerProfilesCapabilityID      = "crm.updateCustomerProfiles"
	restoreCustomerProfilesCapabilityID     = "crm.restoreCustomerProfiles"
	reapplyCustomerProfilesCapabilityID     = "crm.reapplyCustomerProfiles"
	listCustomersCapabilityID               = "crm.listCustomers"
	crmGetCustomerProfileCapabilityID       = "crm.getCustomerProfile"
	listCRMCustomerCollectionCapabilityID   = "crm.listCustomerCollection"
	listCustomerViewsCapabilityID           = "crm.listCustomerViews"
	listDealsCapabilityID                   = "crm.listDeals"
	pipelineReportCapabilityID              = "crm.pipelineReport"
	listTasksCapabilityID                   = "crm.listTasks"
	customerTimelineCapabilityID            = "crm.customerTimeline"
	createInvoiceCapabilityID               = "accounting.createInvoice"
	recordFxRateCapabilityID                = "accounting.recordFxRate"
	recordPaymentCapabilityID               = "accounting.recordPayment"
	reversePaymentCapabilityID              = "accounting.reversePayment"
	trialBalanceCapabilityID                = "accounting.trialBalance"
	createProjectCapabilityID               = "projects.createProject"
	archiveProjectCapabilityID              = "projects.archiveProject"
	createProjectTaskCapabilityID           = "projects.createTask"
	moveProjectTaskCapabilityID             = "projects.moveTask"
	assignProjectTaskCapabilityID           = "projects.assignTask"
	restoreProjectCapabilityID              = "projects.restoreProject"
	deleteProjectTaskCapabilityID           = "projects.deleteTask"
	restoreProjectTaskCapabilityID          = "projects.restoreTask"
	restoreProjectTaskPlacementCapabilityID = "projects.restoreTaskPlacement"
	restoreProjectTaskAssigneeCapabilityID  = "projects.restoreTaskAssignment"
	iamListMembersCapabilityID              = "iam.listMembers"
	scimProvisionUserCapabilityID           = "iam.scimProvisionUser"
	iamCreateRoleCapabilityID               = "iam.createRole"
	iamUpdateRolePermissionsCapabilityID    = "iam.updateRolePermissions"
	iamAssignRoleCapabilityID               = "iam.assignRole"
	iamInviteMemberCapabilityID             = "iam.inviteMember"
	iamBootstrapOrganizationCapabilityID    = "iam.bootstrapOrganization"
)
const approvalTTL = 7 * 24 * time.Hour

type capabilitySpec struct {
	module      string
	permission  string
	risk        string
	title       string
	intent      string
	inputSchema string
	// agentHidden is a reviewed reason to keep a capability out of model
	// discovery while still allowing a human or internal system actor to use
	// it. Empty means the capability is agent-visible when supported.
	agentHidden          string
	approvalExempt       bool
	executionScope       string
	moneyThresholdMinor  int64
	inverseCapabilityID  string
	inverseInputSource   string
	inverseFields        []string
	inverseFieldMappings []inverseFieldMapping
	oneTimeOutput        bool
	humanOnly            bool
}

type inverseFieldMapping struct {
	outputField string
	inputField  string
}

var capabilitySpecs = map[string]capabilitySpec{
	createCustomerCapabilityID:           {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.deactivateCustomer"},
	saveCustomerViewCapabilityID:         {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.restoreCustomerView"},
	restoreCustomerViewCapabilityID:      {module: "crm", permission: "crm.write", risk: "write"},
	deactivateCustomerCapabilityID:       {module: "crm", permission: "crm.write", risk: "write"},
	mergeCustomersCapabilityID:           {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.restoreCustomerMerge"},
	restoreCustomerMergeCapabilityID:     {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.mergeCustomers"},
	importCustomersCapabilityID:          {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.undoCustomerImport"},
	undoCustomerImportCapabilityID:       {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.restoreImportedCustomers"},
	restoreImportedCustomersCapabilityID: {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.undoCustomerImport"},
	updateCustomerProfilesCapabilityID:   {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.restoreCustomerProfiles"},
	restoreCustomerProfilesCapabilityID:  {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.reapplyCustomerProfiles"},
	reapplyCustomerProfilesCapabilityID:  {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.restoreCustomerProfiles"},
	listCustomersCapabilityID:            {module: "crm", permission: "crm.read", risk: "read"},
	crmGetCustomerProfileCapabilityID: {
		module: "crm", permission: "crm.read", risk: "read",
		title:       "Read customer profile",
		intent:      "Read one customer's CRM profile: name, contact details, owner, tags, notes, status, merged records, last activity, purchase count, and lifetime POS spend in minor units. Use it when a person asks what the business knows about a customer and you already have the customer id.",
		inputSchema: `{"type":"object","properties":{"customerId":{"type":"string","format":"uuid","description":"Customer UUID from crm.listCustomers or resolve_entity."}},"required":["customerId"],"additionalProperties":false}`,
	},
	listCRMCustomerCollectionCapabilityID: {module: "crm", permission: "crm.read", risk: "read", humanOnly: true},
	listCustomerViewsCapabilityID:         {module: "crm", permission: "crm.read", risk: "read"},
	listDealsCapabilityID:                 {module: "crm", permission: "crm.read", risk: "read"},
	documentsListDocsCapabilityID:         {module: "documents", permission: "documents.read", risk: "read"},
	documentsListIngestedCapabilityID:     {module: "documents", permission: "documents.read", risk: "read"},
	documentsListDocVersionsCapabilityID:  {module: "documents", permission: "documents.read", risk: "read"},
	documentsGetDocVersionCapabilityID:    {module: "documents", permission: "documents.read", risk: "read"},
	pipelineReportCapabilityID:            {module: "crm", permission: "crm.read", risk: "read"},
	listTasksCapabilityID:                 {module: "crm", permission: "crm.read", risk: "read"},
	customerTimelineCapabilityID:          {module: "crm", permission: "crm.read", risk: "read"},
	createDealCapabilityID:                {module: "crm", permission: "crm.write", risk: "write"},
	moveDealStageCapabilityID:             {module: "crm", permission: "crm.write", risk: "write"},
	convertLeadCapabilityID:               {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: undoLeadConversionCapabilityID, inverseInputSource: "output", inverseFields: []string{"conversionIntentId"}},
	undoLeadConversionCapabilityID:        {module: "crm", permission: "crm.write", risk: "destructive", inverseCapabilityID: reapplyLeadConversionCapabilityID, inverseInputSource: "output", inverseFields: []string{"undoIntentId"}},
	reapplyLeadConversionCapabilityID:     {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: undoLeadConversionCapabilityID, inverseInputSource: "output", inverseFields: []string{"conversionIntentId"}},
	createTaskCapabilityID:                {module: "crm", permission: "crm.write", risk: "write"},
	completeTaskCapabilityID:              {module: "crm", permission: "crm.write", risk: "write"},
	updateTaskDetailsCapabilityID:         {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.restoreTaskDetails"},
	restoreTaskDetailsCapabilityID:        {module: "crm", permission: "crm.write", risk: "write", inverseCapabilityID: "crm.updateTaskDetails"},
	createQuoteCapabilityID:               {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.declineQuote"},
	acceptQuoteCapabilityID:               {module: "accounting", permission: "accounting.write", risk: "write"},
	declineQuoteCapabilityID:              {module: "accounting", permission: "accounting.write", risk: "write"},
	expireQuoteCapabilityID:               {module: "accounting", permission: "accounting.write", risk: "write"},
	listQuotesCapabilityID:                {module: "accounting", permission: "accounting.read", risk: "read"},
	createRecurringTemplateCapabilityID:   {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.pauseRecurringTemplate"},
	pauseRecurringTemplateCapabilityID:    {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.resumeRecurringTemplate"},
	resumeRecurringTemplateCapabilityID:   {module: "accounting", permission: "accounting.write", risk: "write"},
	listRecurringTemplatesCapabilityID:    {module: "accounting", permission: "accounting.read", risk: "read"},
	hrHireEmployeeCapabilityID:            {module: "hr", permission: "hr.write", risk: "write", inverseCapabilityID: "hr.deactivateEmployee"},
	hrDeactivateEmployeeCapabilityID:      {module: "hr", permission: "hr.write", risk: "write"},
	hrListEmployeesCapabilityID:           {module: "hr", permission: "hr.read", risk: "read"},
	hrReportCapabilityID:                  {module: "hr", permission: "hr.read", risk: "read"},
	hrUpdateEmployeeStructureCapabilityID: {module: "hr", permission: "hr.write", risk: "write"},
	salesCreateOrderCapabilityID:          {module: "sales", permission: "sales.write", risk: "write", inverseCapabilityID: "sales.cancelOrder"},
	salesCreateOrderFromQuoteCapabilityID: {
		module: "sales", permission: "sales.write", risk: "write", inverseCapabilityID: "sales.cancelOrder",
		title:       "Create sales order from quote",
		intent:      "Award a sent quote into a draft sales order with the same lines so credit checks, stock reservations, fulfilment, invoicing, and collection continue from one record.",
		inputSchema: `{"type":"object","properties":{"quoteId":{"type":"string","format":"uuid"}},"required":["quoteId"],"additionalProperties":false}`,
	},
	salesUpdateDraftOrderCapabilityID:      {module: "sales", permission: "sales.write", risk: "write", inverseCapabilityID: salesRestoreDraftOrderCapabilityID},
	salesRestoreDraftOrderCapabilityID:     {module: "sales", permission: "sales.write", risk: "write", inverseCapabilityID: salesUpdateDraftOrderCapabilityID, agentHidden: "internal inverse checkpoint used by the session revert path; callers edit through sales.updateDraftOrder"},
	salesConfirmOrderCapabilityID:          {module: "sales", permission: "sales.write", risk: "write", inverseCapabilityID: "sales.cancelOrder"},
	salesDeliverOrderCapabilityID:          {module: "sales", permission: "sales.write", risk: "write"},
	salesCancelOrderCapabilityID:           {module: "sales", permission: "sales.write", risk: "write"},
	salesListOrdersCapabilityID:            {module: "sales", permission: "sales.read", risk: "read"},
	createInvoiceCapabilityID:              {module: "accounting", permission: "accounting.write", risk: "write"},
	recordFxRateCapabilityID:               {module: "accounting", permission: "accounting.post", risk: "write"},
	recordPaymentCapabilityID:              {module: "accounting", permission: "accounting.post", risk: "money", moneyThresholdMinor: 50_000, inverseCapabilityID: "accounting.reversePayment"},
	reversePaymentCapabilityID:             {module: "accounting", permission: "accounting.post", risk: "money"},
	trialBalanceCapabilityID:               {module: "accounting", permission: "accounting.read", risk: "read"},
	submitExpenseClaimCapabilityID:         {module: "accounting", permission: "expenses.submit", risk: "write", inverseCapabilityID: "accounting.decideExpenseClaim"},
	decideExpenseClaimCapabilityID:         {module: "accounting", permission: "expenses.decide", risk: "write"},
	payExpenseClaimCapabilityID:            {module: "accounting", permission: "accounting.post", risk: "money", moneyThresholdMinor: 50_000},
	listExpenseClaimsCapabilityID:          {module: "accounting", permission: "expenses.decide", risk: "read"},
	listExpensePoliciesCapabilityID:        {module: "accounting", permission: "expenses.decide", risk: "read"},
	setExpensePolicyCapabilityID:           {module: "accounting", permission: "expenses.decide", risk: "write"},
	createVendorCapabilityID:               {module: "purchasing", permission: "purchasing.write", risk: "write"},
	createPurchaseOrderCapabilityID:        {module: "purchasing", permission: "purchasing.write", risk: "money", moneyThresholdMinor: 0},
	receiveGoodsCapabilityID:               {module: "purchasing", permission: "purchasing.write", risk: "write"},
	returnGoodsCapabilityID:                {module: "purchasing", permission: "purchasing.write", risk: "write"},
	createBillCapabilityID:                 {module: "purchasing", permission: "purchasing.write", risk: "write", inverseCapabilityID: "accounting.reverseEntry"},
	payBillCapabilityID:                    {module: "purchasing", permission: "purchasing.post", risk: "money", moneyThresholdMinor: 50_000, inverseCapabilityID: "purchasing.reverseVendorPayment"},
	reverseVendorPaymentCapabilityID:       {module: "purchasing", permission: "purchasing.post", risk: "money"},
	inventoryAdjustStockCapabilityID:       {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryCreateCycleCountCapabilityID:  {module: "inventory", permission: "inventory.write", risk: "write", inverseCapabilityID: "inventory.cancelCycleCount"},
	inventoryRecordCycleCountsCapabilityID: {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryPostCycleCountCapabilityID:    {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryCancelCycleCountCapabilityID:  {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryListCycleCountsCapabilityID:   {module: "inventory", permission: "inventory.read", risk: "read"},
	inventoryCreateTransferCapabilityID:    {module: "inventory", permission: "inventory.write", risk: "write", inverseCapabilityID: "inventory.cancelTransfer"},
	inventoryConfirmTransferCapabilityID:   {module: "inventory", permission: "inventory.write", risk: "write", inverseCapabilityID: "inventory.reverseTransfer"},
	inventoryCancelTransferCapabilityID:    {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryReverseTransferCapabilityID:   {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryListTransfersCapabilityID:     {module: "inventory", permission: "inventory.read", risk: "read"},
	posOpenSessionCapabilityID:             {module: "pos", permission: "pos.write", risk: "write"},
	posCompleteSaleCapabilityID:            {module: "pos", permission: "pos.sell", risk: "money", moneyThresholdMinor: 100_000, inverseCapabilityID: "pos.returnSale"},
	posCloseSessionCapabilityID:            {module: "pos", permission: "pos.write", risk: "write"},
	posReturnSaleCapabilityID:              {module: "pos", permission: "pos.sell", risk: "money"},
	posShiftSummaryCapabilityID:            {module: "pos", permission: "pos.read", risk: "read"},
	posListSessionsCapabilityID: {
		module: "pos", permission: "pos.read", risk: "read",
		title:       "List POS sessions",
		intent:      "List the organization's POS register sessions, newest first, with register, status, opening float, expected and counted cash, variance, and open or close times. Use the session id with pos.shiftSummary for details.",
		inputSchema: `{"type":"object","properties":{},"additionalProperties":false}`,
	},
	creditNoteCapabilityID:                              {module: "accounting", permission: "accounting.post", risk: "money"},
	shareInvoiceCapabilityID:                            {module: "accounting", permission: "accounting.write", risk: "write"},
	generateDueInvoicesCapabilityID:                     {module: "accounting", permission: "accounting.write", risk: "write"},
	reverseEntryCapabilityID:                            {module: "accounting", permission: "accounting.post", risk: "money"},
	addBankAccountCapabilityID:                          {module: "accounting", permission: "accounting.write", risk: "write"},
	importBankFeedCapabilityID:                          {module: "accounting", permission: "accounting.write", risk: "write"},
	deleteBankTransactionCapabilityID:                   {module: "accounting", permission: "accounting.write", risk: "write"},
	matchBankTransactionCapabilityID:                    {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.unmatchBankTransaction"},
	unmatchBankTransactionCapabilityID:                  {module: "accounting", permission: "accounting.write", risk: "write"},
	bankReconciliationCapabilityID:                      {module: "accounting", permission: "accounting.read", risk: "read"},
	excludeBankTransactionCapabilityID:                  {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.unexcludeBankTransaction"},
	unexcludeBankTransactionCapabilityID:                {module: "accounting", permission: "accounting.write", risk: "write"},
	bankSummaryCapabilityID:                             {module: "accounting", permission: "accounting.read", risk: "read"},
	listBankingWorkspaceCapabilityID:                    {module: "accounting", permission: "accounting.read", risk: "read"},
	createPurchaseRequestCapabilityID:                   {module: "purchasing", permission: "purchasing.write", risk: "write"},
	decidePurchaseRequestCapabilityID:                   {module: "purchasing", permission: "purchasing.write", risk: "write"},
	createRfqCapabilityID:                               {module: "purchasing", permission: "purchasing.write", risk: "write"},
	recordQuoteCapabilityID:                             {module: "purchasing", permission: "purchasing.write", risk: "write"},
	selectWinningQuoteCapabilityID:                      {module: "purchasing", permission: "purchasing.write", risk: "money", moneyThresholdMinor: 0},
	upsertOperationalRecordCapabilityID:                 {module: "operations", permission: "operations.write", risk: "write"},
	getOperationalRecordCapabilityID:                    {module: "operations", permission: "operations.read", risk: "read"},
	listOperationalRecordsCapabilityID:                  {module: "operations", permission: "operations.read", risk: "read"},
	listPurchaseWorkflowCapabilityID:                    {module: "purchasing", permission: "purchasing.read", risk: "read"},
	inventoryCreateItemCapabilityID:                     {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryUpdateItemCapabilityID:                     {module: "inventory", permission: "inventory.write", risk: "write", inverseCapabilityID: "inventory.restoreItem"},
	inventoryRestoreItemCapabilityID:                    {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryArchiveItemCapabilityID:                    {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryCreateLocationCapabilityID:                 {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryListLocationsCapabilityID:                  {module: "inventory", permission: "inventory.read", risk: "read"},
	inventoryListLocationRecordsCapabilityID:            {module: "inventory", permission: "inventory.read", risk: "read"},
	inventoryListItemMetadataCapabilityID:               {module: "inventory", permission: "inventory.read", risk: "read"},
	inventoryLookupByBarcodeCapabilityID:                {module: "inventory", permission: "inventory.read", risk: "read"},
	inventoryImportItemsCapabilityID:                    {module: "inventory", permission: "inventory.write", risk: "write", inverseCapabilityID: "inventory.undoItemImport"},
	inventoryUndoItemImportCapabilityID:                 {module: "inventory", permission: "inventory.write", risk: "write", inverseCapabilityID: "inventory.restoreItemImport"},
	inventoryRestoreItemImportCapabilityID:              {module: "inventory", permission: "inventory.write", risk: "write", inverseCapabilityID: "inventory.undoItemImport"},
	inventoryReserveStockCapabilityID:                   {module: "inventory", permission: "inventory.write", risk: "write", inverseCapabilityID: "inventory.releaseReservation"},
	inventoryReleaseReservationCapabilityID:             {module: "inventory", permission: "inventory.write", risk: "write"},
	inventoryListReservationsCapabilityID:               {module: "inventory", permission: "inventory.read", risk: "read"},
	createPaymentRunCapabilityID:                        {module: "purchasing", permission: "purchasing.write", risk: "write", inverseCapabilityID: "purchasing.cancelPaymentRunDraft"},
	cancelPaymentRunDraftCapabilityID:                   {module: "purchasing", permission: "purchasing.write", risk: "write", inverseCapabilityID: "purchasing.restorePaymentRunDraft"},
	restorePaymentRunDraftCapabilityID:                  {module: "purchasing", permission: "purchasing.write", risk: "write", inverseCapabilityID: "purchasing.cancelPaymentRunDraft"},
	instructPaymentRunCapabilityID:                      {module: "purchasing", permission: "purchasing.post", risk: "money", inverseCapabilityID: "purchasing.reversePaymentRun"},
	reversePaymentRunCapabilityID:                       {module: "purchasing", permission: "purchasing.post", risk: "money"},
	listPaymentRunsCapabilityID:                         {module: "purchasing", permission: "purchasing.read", risk: "read"},
	listPaymentRunBillsCapabilityID:                     {module: "purchasing", permission: "purchasing.read", risk: "read"},
	apAgingCapabilityID:                                 {module: "purchasing", permission: "purchasing.read", risk: "read"},
	periodCloseWorkbenchCapabilityID:                    {module: "accounting", permission: "accounting.read", risk: "read"},
	updatePeriodCloseCheckCapabilityID:                  {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.restorePeriodCloseCheck"},
	restorePeriodCloseCheckCapabilityID:                 {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.updatePeriodCloseCheck"},
	closePeriodCapabilityID:                             {module: "accounting", permission: "accounting.admin", risk: "destructive", inverseCapabilityID: "accounting.reopenPeriod"},
	reopenPeriodCapabilityID:                            {module: "accounting", permission: "accounting.admin", risk: "destructive"},
	closeYearCapabilityID:                               {module: "accounting", permission: "accounting.admin", risk: "destructive", inverseCapabilityID: "accounting.reverseEntry"},
	saveBudgetScenarioCapabilityID:                      {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.undoBudgetScenarioVersion"},
	undoBudgetScenarioVersionCapabilityID:               {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.restoreBudgetScenarioVersion"},
	restoreBudgetScenarioVersionCapabilityID:            {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.undoBudgetScenarioVersion"},
	listBudgetScenariosCapabilityID:                     {module: "accounting", permission: "accounting.read", risk: "read"},
	budgetActualVsPlanCapabilityID:                      {module: "accounting", permission: "accounting.read", risk: "read"},
	listTaxCodesCapabilityID:                            {module: "accounting", permission: "accounting.read", risk: "read"},
	createTaxProfileCapabilityID:                        {module: "accounting", permission: "accounting.admin", risk: "write", inverseCapabilityID: "accounting.removeTaxProfile"},
	removeTaxProfileCapabilityID:                        {module: "accounting", permission: "accounting.admin", risk: "write", inverseCapabilityID: "accounting.createTaxProfile"},
	createTaxCodeCapabilityID:                           {module: "accounting", permission: "accounting.admin", risk: "write", inverseCapabilityID: "accounting.archiveTaxCode"},
	archiveTaxCodeCapabilityID:                          {module: "accounting", permission: "accounting.admin", risk: "write", inverseCapabilityID: "accounting.activateTaxCode"},
	activateTaxCodeCapabilityID:                         {module: "accounting", permission: "accounting.admin", risk: "write", inverseCapabilityID: "accounting.archiveTaxCode"},
	createTaxReturnCapabilityID:                         {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.cancelTaxReturnDraft"},
	cancelTaxReturnDraftCapabilityID:                    {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.restoreTaxReturnDraft"},
	restoreTaxReturnDraftCapabilityID:                   {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.cancelTaxReturnDraft"},
	recordTaxReturnSubmissionCapabilityID:               {module: "accounting", permission: "accounting.post", risk: "money"},
	createTaxReturnAmendmentCapabilityID:                {module: "accounting", permission: "accounting.write", risk: "write", inverseCapabilityID: "accounting.cancelTaxReturnDraft"},
	recordTaxReturnAcknowledgmentCapabilityID:           {module: "accounting", permission: "accounting.admin", risk: "write"},
	fileSalesTaxReturnCapabilityID:                      {module: "accounting", permission: "accounting.post", risk: "money", inverseCapabilityID: "accounting.reverseEntry"},
	hrRequestLeaveCapabilityID:                          {module: "hr", permission: "hr.write", risk: "write", inverseCapabilityID: "hr.cancelLeave"},
	hrCancelLeaveCapabilityID:                           {module: "hr", permission: "hr.write", risk: "write"},
	hrDecideLeaveCapabilityID:                           {module: "hr", permission: "hr.write", risk: "write"},
	hrLogTimeCapabilityID:                               {module: "hr", permission: "hr.write", risk: "write"},
	hrDecideTimeEntryCapabilityID:                       {module: "hr", permission: "hr.write", risk: "write"},
	hrClockInCapabilityID:                               {module: "hr", permission: "hr.write", risk: "write"},
	hrClockOutCapabilityID:                              {module: "hr", permission: "hr.write", risk: "write"},
	hrLeaveBalanceCapabilityID:                          {module: "hr", permission: "hr.read", risk: "read"},
	hrLeaveCalendarCapabilityID:                         {module: "hr", permission: "hr.read", risk: "read"},
	hrTimeReportCapabilityID:                            {module: "hr", permission: "hr.read", risk: "read"},
	hrPendingTimeEntriesCapabilityID:                    {module: "hr", permission: "hr.read", risk: "read"},
	hrCreatePayrollRunCapabilityID:                      {module: "hr", permission: "hr.write", risk: "write", inverseCapabilityID: "hr.voidPayrollRun"},
	hrExecutePayrollRunCapabilityID:                     {module: "hr", permission: "hr.write", risk: "money", moneyThresholdMinor: 0, inverseCapabilityID: "hr.reversePayrollPosting"},
	hrVoidPayrollRunCapabilityID:                        {module: "hr", permission: "hr.write", risk: "destructive"},
	hrReversePayrollPostingCapabilityID:                 {module: "hr", permission: "hr.write", risk: "destructive"},
	hrAddApplicantCapabilityID:                          {module: "hr", permission: "hr.write", risk: "write"},
	hrMoveApplicantCapabilityID:                         {module: "hr", permission: "hr.write", risk: "write"},
	hrHireApplicantCapabilityID:                         {module: "hr", permission: "hr.write", risk: "write"},
	hrListApplicantsCapabilityID:                        {module: "hr", permission: "hr.read", risk: "read"},
	billCreditNoteCapabilityID:                          {module: "purchasing", permission: "purchasing.write", risk: "money"},
	closePurchaseOrderCapabilityID:                      {module: "purchasing", permission: "purchasing.write", risk: "write"},
	listReceiptsCapabilityID:                            {module: "purchasing", permission: "purchasing.read", risk: "read"},
	inventoryPostValuationSummaryCapabilityID:           {module: "inventory", permission: "inventory.write", risk: "money", inverseCapabilityID: "inventory.reverseValuationSummary"},
	inventoryReverseValuationSummaryCapabilityID:        {module: "inventory", permission: "inventory.write", risk: "money"},
	inventoryStockReportCapabilityID:                    {module: "inventory", permission: "inventory.read", risk: "read"},
	inventoryReplenishmentPlanCapabilityID:              {module: "inventory", permission: "inventory.read", risk: "read"},
	inventoryItemHistoryCapabilityID:                    {module: "inventory", permission: "inventory.read", risk: "read"},
	inventoryListLotsCapabilityID:                       {module: "inventory", permission: "inventory.read", risk: "read"},
	inventoryRebuildStockProjectionsCapabilityID:        {module: "inventory", permission: "inventory.admin", risk: "write"},
	reportCurrencyMetadataCapabilityID:                  {module: "accounting", permission: "accounting.read", risk: "read"},
	incomeStatementCapabilityID:                         {module: "accounting", permission: "accounting.read", risk: "read"},
	balanceSheetCapabilityID:                            {module: "accounting", permission: "accounting.read", risk: "read"},
	listInvoicesCapabilityID:                            {module: "accounting", permission: "accounting.read", risk: "read"},
	arAgingCapabilityID:                                 {module: "accounting", permission: "accounting.read", risk: "read"},
	accountingOverviewCapabilityID:                      {module: "accounting", permission: "accounting.read", risk: "read"},
	cashBasisReportCapabilityID:                         {module: "accounting", permission: "accounting.read", risk: "read"},
	customerStatementCapabilityID:                       {module: "accounting", permission: "accounting.read", risk: "read"},
	salesTaxReportCapabilityID:                          {module: "accounting", permission: "accounting.read", risk: "read"},
	cashFlowCapabilityID:                                {module: "accounting", permission: "accounting.read", risk: "read"},
	cashForecastCapabilityID:                            {module: "accounting", permission: "accounting.read", risk: "read"},
	unrealizedFxExposureCapabilityID:                    {module: "accounting", permission: "accounting.read", risk: "read"},
	revalueForeignReceivablesCapabilityID:               {module: "accounting", permission: "accounting.post", risk: "money", inverseCapabilityID: "accounting.reversePeriodFxRevaluation"},
	reversePeriodFxRevaluationCapabilityID:              {module: "accounting", permission: "accounting.post", risk: "money", inverseCapabilityID: "accounting.revalueForeignReceivables"},
	buildRemindersCapabilityID:                          {module: "accounting", permission: "accounting.read", risk: "read"},
	manufacturingCreateWorkOrderCapabilityID:            {module: "manufacturing", permission: "manufacturing.write", risk: "write", inverseCapabilityID: "manufacturing.cancelWorkOrder"},
	manufacturingReleaseWorkOrderCapabilityID:           {module: "manufacturing", permission: "manufacturing.write", risk: "write", inverseCapabilityID: "manufacturing.cancelWorkOrder"},
	manufacturingCompleteWorkOrderCapabilityID:          {module: "manufacturing", permission: "manufacturing.write", risk: "write", inverseCapabilityID: "manufacturing.reverseProductionRun"},
	manufacturingCancelWorkOrderCapabilityID:            {module: "manufacturing", permission: "manufacturing.write", risk: "write"},
	manufacturingReverseProductionRunCapabilityID:       {module: "manufacturing", permission: "manufacturing.write", risk: "destructive"},
	manufacturingCheckProductionFeasibilityCapabilityID: {module: "manufacturing", permission: "manufacturing.read", risk: "read"},
	manufacturingWorkOrdersListCapabilityID:             {module: "manufacturing", permission: "manufacturing.read", risk: "read"},
	manufacturingProduceFromBomCapabilityID:             {module: "manufacturing", permission: "manufacturing.write", risk: "write", inverseCapabilityID: "manufacturing.reverseProductionRun"},
	manufacturingDefineBomCapabilityID: {module: "manufacturing", permission: "manufacturing.write", risk: "write", inverseCapabilityID: manufacturingRestoreBomCapabilityID, inverseInputSource: "output", inverseFieldMappings: []inverseFieldMapping{
		{outputField: "assemblySku", inputField: "assemblySku"}, {outputField: "components", inputField: "expectedComponents"}, {outputField: "previousComponents", inputField: "components"},
	}},
	manufacturingDeleteBomCapabilityID: {module: "manufacturing", permission: "manufacturing.write", risk: "destructive", inverseCapabilityID: manufacturingRestoreBomCapabilityID, inverseInputSource: "output", inverseFieldMappings: []inverseFieldMapping{
		{outputField: "assemblySku", inputField: "assemblySku"}, {outputField: "components", inputField: "expectedComponents"}, {outputField: "previousComponents", inputField: "components"},
	}},
	manufacturingRestoreBomCapabilityID: {module: "manufacturing", permission: "manufacturing.write", risk: "write", inverseCapabilityID: manufacturingDefineBomCapabilityID, inverseInputSource: "output", inverseFieldMappings: []inverseFieldMapping{
		{outputField: "assemblySku", inputField: "assemblySku"}, {outputField: "components", inputField: "expectedComponents"}, {outputField: "previousComponents", inputField: "components"},
	}},
	manufacturingBomTreeCapabilityID:        {module: "manufacturing", permission: "manufacturing.read", risk: "read"},
	manufacturingBomReportCapabilityID:      {module: "manufacturing", permission: "manufacturing.read", risk: "read"},
	manufacturingCostPreviewCapabilityID:    {module: "manufacturing", permission: "manufacturing.read", risk: "read"},
	manufacturingLotTraceCapabilityID:       {module: "manufacturing", permission: "manufacturing.read", risk: "read"},
	manufacturingProductionRunsCapabilityID: {module: "manufacturing", permission: "manufacturing.read", risk: "read"},
	manufacturingOverviewReportCapabilityID: {module: "manufacturing", permission: "manufacturing.read", risk: "read"},
	marketingCreateSegmentCapabilityID:      {module: "marketing", permission: "marketing.write", risk: "write"},
	marketingCreateCampaignCapabilityID:     {module: "marketing", permission: "marketing.write", risk: "write"},
	marketingSendCampaignCapabilityID:       {module: "marketing", permission: "marketing.write", risk: "write"},
	marketingCampaignAnalyticsCapabilityID:  {module: "marketing", permission: "marketing.read", risk: "read"},
	marketingOverviewSnapshotCapabilityID:   {module: "marketing", permission: "marketing.read", risk: "read"},
	hrCreateOpeningCapabilityID:             {module: "hr", permission: "hr.write", risk: "write", inverseCapabilityID: "hr.closeOpening"},
	hrCloseOpeningCapabilityID:              {module: "hr", permission: "hr.write", risk: "write"},
	iamSetModulesCapabilityID:               {module: "iam", permission: "iam.admin", risk: "identity", inverseCapabilityID: "iam.restoreModules"},
	iamRestoreModulesCapabilityID:           {module: "iam", permission: "iam.admin", risk: "identity"},
	iamSetModuleConfigCapabilityID:          {module: "iam", permission: "iam.admin", risk: "write"},
	iamGetOrgPolicyCapabilityID: {
		module: "iam", permission: "iam.read", risk: "read",
		title:       "Read org approval policy",
		intent:      "Read the organization's approval policy: the highest risk class that can run autonomously, the money threshold in minor units, and the risk classes that always need human approval. Use it to explain why an action needs approval or to propose a policy change.",
		inputSchema: `{"type":"object","properties":{},"additionalProperties":false}`,
	},
	iamSetOrgPolicyCapabilityID:   {module: "iam", permission: "iam.admin", risk: "identity"},
	iamSetOrgBrandingCapabilityID: {module: "iam", permission: "iam.admin", risk: "write"},
	iamSetAgentSoulCapabilityID: {
		module: "iam", permission: "iam.admin", risk: "write",
		title:               "Set agent persona",
		intent:              "Replace the organization's standing agent persona, the instructions every agent turn follows. The previous persona is returned so the change can be restored.",
		inputSchema:         `{"type":"object","properties":{"agentSoul":{"type":"string","maxLength":8000,"description":"Standing instructions, voice, and hard rules for every agent turn. An empty string clears the persona."}},"required":["agentSoul"],"additionalProperties":false}`,
		inverseCapabilityID: iamRestoreAgentSoulCapabilityID, inverseInputSource: "output",
		inverseFieldMappings: []inverseFieldMapping{{outputField: "previousAgentSoul", inputField: "agentSoul"}},
	},
	iamRestoreAgentSoulCapabilityID: {
		module: "iam", permission: "iam.admin", risk: "write",
		title:               "Restore agent persona",
		intent:              "Restore a previously captured organization agent persona after an authorized change. The previous persona is returned so the restore can be reversed again.",
		inputSchema:         `{"type":"object","properties":{"agentSoul":{"type":"string","maxLength":8000}},"required":["agentSoul"],"additionalProperties":false}`,
		agentHidden:         "internal inverse checkpoint used by the session revert path; people edit through iam.setAgentSoul",
		inverseCapabilityID: iamSetAgentSoulCapabilityID, inverseInputSource: "output",
		inverseFieldMappings: []inverseFieldMapping{{outputField: "previousAgentSoul", inputField: "agentSoul"}},
	},
	purchasingSupplierPerformanceCapabilityID: {module: "purchasing", permission: "purchasing.read", risk: "read"},
	purchasingListWorkspaceCapabilityID:       {module: "purchasing", permission: "purchasing.read", risk: "read"},
	purchasingListVendorsCapabilityID:         {module: "purchasing", permission: "purchasing.read", risk: "read"},
	purchasingGetPurchaseOrderCapabilityID:    {module: "purchasing", permission: "purchasing.read", risk: "read"},
	purchasingPriceHistoryCapabilityID:        {module: "purchasing", permission: "purchasing.read", risk: "read"},
	purchasingSupplierStatementCapabilityID:   {module: "purchasing", permission: "purchasing.read", risk: "read"},
	signalsListCapabilityID:                   {module: "signals", permission: "signals.read", risk: "read"},
	skillsFindCapabilityID:                    {module: "skills", permission: "documents.read", risk: "read"},
	skillsLoadCapabilityID:                    {module: "skills", permission: "documents.read", risk: "read"},
	routinesCreateCapabilityID:                {module: "routines", permission: "routines.write", risk: "write", inverseCapabilityID: "routines.delete"},
	routinesListCapabilityID:                  {module: "routines", permission: "routines.read", risk: "read"},
	routinesUpdateCapabilityID:                {module: "routines", permission: "routines.write", risk: "write"},
	routinesDeleteCapabilityID:                {module: "routines", permission: "routines.write", risk: "write", inverseCapabilityID: "routines.create"},
	routinesRunNowCapabilityID:                {module: "routines", permission: "routines.write", risk: "write"},
	analyticsRenderReportCapabilityID:         {module: "analytics", permission: "analytics.report", risk: "read"},
	analyticsPipelineByStageCapabilityID:      {module: "analytics", permission: "crm.read", risk: "read"},
	analyticsRevenueByMonthCapabilityID:       {module: "analytics", permission: "accounting.read", risk: "read"},
	analyticsInvoiceAgingCapabilityID:         {module: "analytics", permission: "accounting.read", risk: "read"},
	analyticsSalesByCustomerCapabilityID:      {module: "analytics", permission: "accounting.read", risk: "read"},
	analyticsStockLevelsCapabilityID:          {module: "analytics", permission: "inventory.read", risk: "read"},
	analyticsExplainChangeCapabilityID:        {module: "analytics", permission: "analytics.report", risk: "read"},
	analyticsAskYourBusinessCapabilityID:      {module: "analytics", permission: "analytics.report", risk: "read"},
	creatorSubmitProposalCapabilityID:         {module: "creator", permission: "platform.creator", risk: "write"},
	creatorListProposalsCapabilityID:          {module: "creator", permission: "platform.creator", risk: "read"},
	// A review is a terminal human decision; an inverse would erase that decision and is intentionally absent.
	creatorReviewProposalCapabilityID:      {module: "creator", permission: "platform.creator", risk: "write", approvalExempt: true, humanOnly: true},
	creatorListCapabilityGapsCapabilityID:  {module: "creator", permission: "platform.creator", risk: "read"},
	creatorScaffoldCapabilityID:            {module: "creator", permission: "platform.creator", risk: "read"},
	creatorVerifyPluginCapabilityID:        {module: "creator", permission: "platform.creator", risk: "read"},
	creatorPublishListingCapabilityID:      {module: "creator", permission: "platform.creator", risk: "write", inverseCapabilityID: creatorRetractListingCapabilityID, inverseInputSource: "output", inverseFields: []string{"slug"}},
	creatorRetractListingCapabilityID:      {module: "creator", permission: "platform.creator", risk: "write"},
	creatorInstallListingCapabilityID:      {module: "creator", permission: "platform.creator", risk: "identity", inverseCapabilityID: creatorUninstallListingCapabilityID, inverseInputSource: "input", inverseFields: []string{"listingId"}},
	creatorUninstallListingCapabilityID:    {module: "creator", permission: "platform.creator", risk: "write"},
	creatorListMarketplaceCapabilityID:     {module: "creator", permission: "platform.browse", risk: "read"},
	creatorStageCandidateCapabilityID:      {module: "creator", permission: "platform.creator", risk: "identity", inverseCapabilityID: creatorRollbackCandidateCapabilityID, inverseInputSource: "output", inverseFields: []string{"releaseId", "candidateDigest"}},
	creatorPromoteCandidateCapabilityID:    {module: "creator", permission: "platform.creator", risk: "identity", inverseCapabilityID: creatorRollbackCandidateCapabilityID, inverseInputSource: "output", inverseFields: []string{"releaseId", "candidateDigest"}},
	creatorRollbackCandidateCapabilityID:   {module: "creator", permission: "platform.creator", risk: "destructive"},
	creatorRecordCanaryOutcomeCapabilityID: {module: "creator", permission: "platform.creator.release", risk: "write"},
	supportStartConversationCapabilityID:   {module: "support", permission: "support.write", risk: "write", inverseCapabilityID: "support.resolveConversation"},
	supportUpdateChannelSettingsCapabilityID: {module: "support", permission: "iam.admin", risk: "write", intent: "Update the organization's support channel reply settings and widget token.", agentHidden: "changes the public widget embed token, so credential handling stays in the human support console", inverseCapabilityID: supportRestoreChannelSettingsCapabilityID, inverseInputSource: "output", inverseFieldMappings: []inverseFieldMapping{
		{outputField: "previous", inputField: "target"},
		{outputField: "current", inputField: "expectedCurrent"},
	}},
	supportRestoreChannelSettingsCapabilityID: {module: "support", permission: "iam.admin", risk: "write", intent: "Restore support channel settings only when the expected state is still current.", agentHidden: "restores the public widget embed token, so credential handling stays in the human support console", inverseCapabilityID: supportRestoreChannelSettingsCapabilityID, inverseInputSource: "output", inverseFieldMappings: []inverseFieldMapping{
		{outputField: "previous", inputField: "target"},
		{outputField: "current", inputField: "expectedCurrent"},
	}},
	supportPostMessageCapabilityID:          {module: "support", permission: "support.write", risk: "write"},
	supportListConversationsCapabilityID:    {module: "support", permission: "support.read", risk: "read"},
	supportListTicketsCapabilityID:          {module: "support", permission: "support.read", risk: "read"},
	supportListLibraryCapabilityID:          {module: "support", permission: "support.read", risk: "read"},
	supportReadConversationCapabilityID:     {module: "support", permission: "support.read", risk: "read"},
	supportLookupOrderStatusCapabilityID:    {module: "support", permission: "support.read", risk: "read"},
	supportSearchKnowledgeCapabilityID:      {module: "support", permission: "support.read", risk: "read"},
	supportEscalateConversationCapabilityID: {module: "support", permission: "support.write", risk: "write", inverseCapabilityID: "support.reopenConversation"},
	supportResolveConversationCapabilityID:  {module: "support", permission: "support.write", risk: "write", inverseCapabilityID: "support.reopenConversation"},
	supportReopenConversationCapabilityID:   {module: "support", permission: "support.write", risk: "write"},
	supportCreateTicketCapabilityID:         {module: "support", permission: "support.write", risk: "write"},
	supportUpdateTicketCapabilityID:         {module: "support", permission: "support.write", risk: "write"},
	supportSuggestCategoryCapabilityID:      {module: "support", permission: "support.read", risk: "read"},
	supportCreateCannedResponseCapabilityID: {module: "support", permission: "support.write", risk: "write"},
	supportCreateKbArticleCapabilityID:      {module: "support", permission: "support.write", risk: "write"},
	createProjectCapabilityID:               {module: "projects", permission: "projects.write", risk: "write", inverseCapabilityID: archiveProjectCapabilityID, inverseInputSource: "output", inverseFields: []string{"projectId"}},
	ProjectBoardReadCapabilityID:            {module: "projects", permission: "projects.read", risk: "read"},
	ProjectCollectionReadCapabilityID:       {module: "projects", permission: "projects.read", risk: "read", title: "List projects", intent: "List the organization's projects with their id, name, active or archived status, due date, and creation time, newest first, so work can be found before opening a board. Optionally filter to active or archived projects.", inputSchema: `{"type":"object","properties":{"status":{"type":"string","enum":["active","archived"],"description":"Optional status filter; omit for every project."}},"additionalProperties":false}`},
	archiveProjectCapabilityID:              {module: "projects", permission: "projects.write", risk: "write", inverseCapabilityID: projectRestoreCapabilityID, inverseInputSource: "output", inverseFields: []string{"projectId"}},
	projectRestoreCapabilityID:              {module: "projects", permission: "projects.write", risk: "write", inverseCapabilityID: archiveProjectCapabilityID, inverseInputSource: "output", inverseFields: []string{"projectId"}},
	createProjectTaskCapabilityID:           {module: "projects", permission: "projects.write", risk: "write", inverseCapabilityID: deleteProjectTaskCapabilityID, inverseInputSource: "output", inverseFields: []string{"taskId", "projectId", "title", "parentTaskId", "status", "priority", "assigneeUserId", "dueAt", "position", "note", "createdAt"}},
	deleteProjectTaskCapabilityID:           {module: "projects", permission: "projects.write", risk: "destructive", inverseCapabilityID: restoreProjectTaskCapabilityID, inverseInputSource: "output", inverseFields: []string{"taskId", "projectId", "title", "parentTaskId", "status", "priority", "assigneeUserId", "dueAt", "position", "note", "createdAt"}},
	restoreProjectTaskCapabilityID:          {module: "projects", permission: "projects.write", risk: "write", inverseCapabilityID: deleteProjectTaskCapabilityID, inverseInputSource: "output", inverseFields: []string{"taskId", "projectId", "title", "parentTaskId", "status", "priority", "assigneeUserId", "dueAt", "position", "note", "createdAt"}},
	moveProjectTaskCapabilityID:             {module: "projects", permission: "projects.write", risk: "write", inverseCapabilityID: restoreProjectTaskPlacementCapabilityID, inverseInputSource: "output", inverseFields: []string{"taskId", "restoreStatus", "restorePosition", "expectedStatus", "expectedPosition"}},
	restoreProjectTaskPlacementCapabilityID: {module: "projects", permission: "projects.write", risk: "write", inverseCapabilityID: moveProjectTaskCapabilityID, inverseInputSource: "output", inverseFields: []string{"taskId", "status", "position"}},
	assignProjectTaskCapabilityID:           {module: "projects", permission: "projects.write", risk: "write", inverseCapabilityID: restoreProjectTaskAssigneeCapabilityID, inverseInputSource: "output", inverseFields: []string{"taskId", "restoreAssigneeUserId", "expectedAssigneeUserId"}},
	restoreProjectTaskAssigneeCapabilityID:  {module: "projects", permission: "projects.write", risk: "write", inverseCapabilityID: assignProjectTaskCapabilityID, inverseInputSource: "output", inverseFields: []string{"taskId", "assigneeUserId"}},
	iamListMembersCapabilityID:              {module: "iam", permission: "iam.read", risk: "read"},
	// SCIM deprovisioning removes role grants and revokes pending invitations.
	// It deliberately has no inverse because an IdP re-provision must not
	// silently restore authorization that an administrator needs to review.
	scimProvisionUserCapabilityID: {module: "iam", permission: "iam.scim.provision", risk: "identity", agentHidden: "external SCIM provisioning is authenticated by an Identity Provider assertion, not an agent turn"},
	// The management handler alone returns the generated bearer. Receipts and
	// ledger events store only the token id and nonsecret metadata.
	SCIMTokenCreateCapabilityID: {module: "iam", permission: "iam.admin", risk: "secret", agentHidden: "returns a one-time bearer credential that must not enter a model transcript", inverseCapabilityID: SCIMTokenRevokeCapabilityID, inverseInputSource: "output", inverseFields: []string{"tokenId"}, oneTimeOutput: true},
	// Revocation is destructive because hash-only storage makes the bearer
	// material unrecoverable, so there is no safe inverse capability.
	SCIMTokenRevokeCapabilityID:             {module: "iam", permission: "iam.admin", risk: "destructive", agentHidden: "requires a token id that is only listed in the human IAM admin console"},
	iamCreateRoleCapabilityID:               {module: "iam", permission: "iam.admin", risk: "identity"},
	iamUpdateRolePermissionsCapabilityID:    {module: "iam", permission: "iam.admin", risk: "identity"},
	iamAssignRoleCapabilityID:               {module: "iam", permission: "iam.admin", risk: "identity"},
	iamInviteMemberCapabilityID:             {module: "iam", permission: "iam.admin", risk: "write"},
	iamBootstrapOrganizationCapabilityID:    {module: "iam", permission: "iam.bootstrapOrganization", risk: "write", executionScope: "pre-organization"},
	settingsConfigureAiProviderCapabilityID: {module: "settings", permission: "iam.admin", risk: "secret", inverseCapabilityID: settingsRestoreAiProviderCapabilityID, inverseInputSource: "output", inverseFields: []string{"config"}},
	settingsRestoreAiProviderCapabilityID:   {module: "settings", permission: "iam.admin", risk: "secret", inverseCapabilityID: settingsConfigureAiProviderCapabilityID, inverseInputSource: "output", inverseFields: []string{"config"}},
	harnessApproveCompositionCapabilityID:   {module: "harness", permission: "harness.approve", risk: "identity"},
}

// The documents and messaging modules register their own spec tables so the
// ids, permissions, risks, and inverses stay next to their parsers and
// handlers instead of growing a second copy in this file.
func init() {
	for id, spec := range DocumentsCapabilitySpecs() {
		capabilitySpecs[id] = spec
	}
	for id, spec := range MessagingCapabilitySpecs() {
		capabilitySpecs[id] = capabilitySpec{
			module:              spec.Module,
			permission:          spec.Permission,
			risk:                spec.Risk,
			approvalExempt:      spec.ApprovalExempt,
			moneyThresholdMinor: spec.MoneyThresholdMinor,
			inverseCapabilityID: spec.InverseCapabilityID,
			inverseInputSource:  spec.InverseInputSource,
			inverseFields:       spec.InverseFields,
		}
	}
	for id, spec := range NotificationReceiptCapabilitySpecs() {
		capabilitySpecs[id] = capabilitySpec{
			module: spec.Module, permission: spec.Permission, risk: spec.Risk,
			inverseCapabilityID: spec.InverseCapabilityID,
			inverseInputSource:  spec.InverseInputSource,
			inverseFields:       spec.InverseFields,
		}
	}
	// Notification specs are registered in this later init, so merge the
	// hand-written tool definitions into the discovery catalog again.
	mergeAgentDefinitionsIntoCatalog()
	RegisterHarnessCapabilities()
}

// RequiresActionIntent reports whether a public caller must supply an
// idempotency intent before a high-impact state change. Reads and ordinary
// reversible writes keep their existing route contracts.
func RequiresActionIntent(capabilityID string) bool {
	spec, ok := capabilitySpecs[capabilityID]
	if !ok {
		return false
	}
	switch spec.risk {
	case "money", "destructive", "identity":
		return true
	default:
		return false
	}
}

func supportedCapability(capabilityID string) bool {
	for _, id := range DocumentsCapabilityIDs() {
		if id == capabilityID {
			return true
		}
	}
	for id := range MessagingCapabilitySpecs() {
		if id == capabilityID {
			return true
		}
	}
	for id := range NotificationReceiptCapabilitySpecs() {
		if id == capabilityID {
			return true
		}
	}
	switch capabilityID {
	case createCustomerCapabilityID, deactivateCustomerCapabilityID, saveCustomerViewCapabilityID, restoreCustomerViewCapabilityID,
		mergeCustomersCapabilityID, restoreCustomerMergeCapabilityID, importCustomersCapabilityID,
		undoCustomerImportCapabilityID, restoreImportedCustomersCapabilityID,
		updateCustomerProfilesCapabilityID, restoreCustomerProfilesCapabilityID, reapplyCustomerProfilesCapabilityID,
		listCustomersCapabilityID, crmGetCustomerProfileCapabilityID, listCRMCustomerCollectionCapabilityID, listCustomerViewsCapabilityID, listDealsCapabilityID, documentsListDocsCapabilityID, documentsListIngestedCapabilityID,
		documentsListDocVersionsCapabilityID, documentsGetDocVersionCapabilityID,
		pipelineReportCapabilityID, listTasksCapabilityID, customerTimelineCapabilityID,
		createDealCapabilityID, moveDealStageCapabilityID, convertLeadCapabilityID, undoLeadConversionCapabilityID, reapplyLeadConversionCapabilityID,
		createTaskCapabilityID, completeTaskCapabilityID, updateTaskDetailsCapabilityID, restoreTaskDetailsCapabilityID,
		createQuoteCapabilityID, acceptQuoteCapabilityID, declineQuoteCapabilityID, expireQuoteCapabilityID, listQuotesCapabilityID,
		createRecurringTemplateCapabilityID, pauseRecurringTemplateCapabilityID, resumeRecurringTemplateCapabilityID, listRecurringTemplatesCapabilityID,
		hrHireEmployeeCapabilityID, hrDeactivateEmployeeCapabilityID, hrListEmployeesCapabilityID, hrReportCapabilityID, hrUpdateEmployeeStructureCapabilityID,
		salesCreateOrderCapabilityID, salesCreateOrderFromQuoteCapabilityID, salesUpdateDraftOrderCapabilityID, salesRestoreDraftOrderCapabilityID, salesConfirmOrderCapabilityID, salesDeliverOrderCapabilityID, salesCancelOrderCapabilityID, salesListOrdersCapabilityID,
		createInvoiceCapabilityID, recordFxRateCapabilityID, recordPaymentCapabilityID, reversePaymentCapabilityID, trialBalanceCapabilityID,
		submitExpenseClaimCapabilityID, decideExpenseClaimCapabilityID, payExpenseClaimCapabilityID, listExpenseClaimsCapabilityID, listExpensePoliciesCapabilityID, setExpensePolicyCapabilityID,
		createVendorCapabilityID, createPurchaseOrderCapabilityID, receiveGoodsCapabilityID, returnGoodsCapabilityID, createBillCapabilityID, payBillCapabilityID, reverseVendorPaymentCapabilityID,
		inventoryAdjustStockCapabilityID, inventoryCreateTransferCapabilityID, inventoryConfirmTransferCapabilityID,
		inventoryCancelTransferCapabilityID, inventoryReverseTransferCapabilityID, inventoryListTransfersCapabilityID,
		inventoryCreateCycleCountCapabilityID, inventoryRecordCycleCountsCapabilityID,
		inventoryPostCycleCountCapabilityID, inventoryCancelCycleCountCapabilityID, inventoryListCycleCountsCapabilityID,
		posOpenSessionCapabilityID, posCompleteSaleCapabilityID, posCloseSessionCapabilityID, posReturnSaleCapabilityID, posShiftSummaryCapabilityID, posListSessionsCapabilityID,
		creditNoteCapabilityID, shareInvoiceCapabilityID, generateDueInvoicesCapabilityID, reverseEntryCapabilityID,
		addBankAccountCapabilityID, importBankFeedCapabilityID, deleteBankTransactionCapabilityID, matchBankTransactionCapabilityID,
		unmatchBankTransactionCapabilityID, bankReconciliationCapabilityID, excludeBankTransactionCapabilityID,
		unexcludeBankTransactionCapabilityID, bankSummaryCapabilityID, listBankingWorkspaceCapabilityID,
		createPurchaseRequestCapabilityID, decidePurchaseRequestCapabilityID, createRfqCapabilityID, recordQuoteCapabilityID,
		selectWinningQuoteCapabilityID, listPurchaseWorkflowCapabilityID,
		upsertOperationalRecordCapabilityID, getOperationalRecordCapabilityID, listOperationalRecordsCapabilityID,
		inventoryCreateItemCapabilityID, inventoryUpdateItemCapabilityID, inventoryRestoreItemCapabilityID,
		inventoryArchiveItemCapabilityID, inventoryCreateLocationCapabilityID, inventoryListLocationsCapabilityID,
		inventoryListLocationRecordsCapabilityID,
		inventoryListItemMetadataCapabilityID,
		inventoryLookupByBarcodeCapabilityID,
		inventoryImportItemsCapabilityID, inventoryUndoItemImportCapabilityID, inventoryRestoreItemImportCapabilityID,
		inventoryReserveStockCapabilityID, inventoryReleaseReservationCapabilityID, inventoryListReservationsCapabilityID,
		createPaymentRunCapabilityID, cancelPaymentRunDraftCapabilityID, restorePaymentRunDraftCapabilityID,
		instructPaymentRunCapabilityID, reversePaymentRunCapabilityID, listPaymentRunsCapabilityID, listPaymentRunBillsCapabilityID, apAgingCapabilityID,
		periodCloseWorkbenchCapabilityID, updatePeriodCloseCheckCapabilityID, restorePeriodCloseCheckCapabilityID,
		closePeriodCapabilityID, reopenPeriodCapabilityID, closeYearCapabilityID,
		saveBudgetScenarioCapabilityID, undoBudgetScenarioVersionCapabilityID, restoreBudgetScenarioVersionCapabilityID,
		listBudgetScenariosCapabilityID, budgetActualVsPlanCapabilityID,
		createTaxProfileCapabilityID, removeTaxProfileCapabilityID, createTaxCodeCapabilityID,
		archiveTaxCodeCapabilityID, activateTaxCodeCapabilityID, listTaxCodesCapabilityID,
		createTaxReturnCapabilityID, cancelTaxReturnDraftCapabilityID, restoreTaxReturnDraftCapabilityID,
		recordTaxReturnSubmissionCapabilityID, createTaxReturnAmendmentCapabilityID,
		recordTaxReturnAcknowledgmentCapabilityID, fileSalesTaxReturnCapabilityID,
		hrRequestLeaveCapabilityID, hrCancelLeaveCapabilityID, hrDecideLeaveCapabilityID,
		hrLogTimeCapabilityID, hrDecideTimeEntryCapabilityID, hrClockInCapabilityID, hrClockOutCapabilityID,
		hrLeaveBalanceCapabilityID, hrLeaveCalendarCapabilityID, hrTimeReportCapabilityID, hrPendingTimeEntriesCapabilityID,
		hrCreatePayrollRunCapabilityID, hrExecutePayrollRunCapabilityID, hrVoidPayrollRunCapabilityID,
		hrReversePayrollPostingCapabilityID, hrAddApplicantCapabilityID, hrMoveApplicantCapabilityID,
		hrHireApplicantCapabilityID, hrListApplicantsCapabilityID,
		billCreditNoteCapabilityID, closePurchaseOrderCapabilityID, listReceiptsCapabilityID,
		inventoryPostValuationSummaryCapabilityID, inventoryReverseValuationSummaryCapabilityID,
		inventoryStockReportCapabilityID, inventoryReplenishmentPlanCapabilityID, inventoryItemHistoryCapabilityID, inventoryListLotsCapabilityID,
		inventoryRebuildStockProjectionsCapabilityID,
		reportCurrencyMetadataCapabilityID, incomeStatementCapabilityID, balanceSheetCapabilityID, listInvoicesCapabilityID, arAgingCapabilityID, accountingOverviewCapabilityID,
		cashBasisReportCapabilityID, customerStatementCapabilityID, salesTaxReportCapabilityID,
		cashFlowCapabilityID, cashForecastCapabilityID,
		unrealizedFxExposureCapabilityID, revalueForeignReceivablesCapabilityID, reversePeriodFxRevaluationCapabilityID,
		buildRemindersCapabilityID,
		manufacturingCreateWorkOrderCapabilityID, manufacturingReleaseWorkOrderCapabilityID,
		manufacturingCompleteWorkOrderCapabilityID, manufacturingCancelWorkOrderCapabilityID,
		manufacturingReverseProductionRunCapabilityID, manufacturingCheckProductionFeasibilityCapabilityID,
		manufacturingWorkOrdersListCapabilityID, manufacturingProduceFromBomCapabilityID,
		manufacturingDefineBomCapabilityID, manufacturingDeleteBomCapabilityID, manufacturingRestoreBomCapabilityID, manufacturingBomTreeCapabilityID,
		manufacturingBomReportCapabilityID, manufacturingCostPreviewCapabilityID, manufacturingLotTraceCapabilityID,
		manufacturingProductionRunsCapabilityID,
		manufacturingOverviewReportCapabilityID,
		marketingCreateSegmentCapabilityID, marketingCreateCampaignCapabilityID, marketingSendCampaignCapabilityID,
		marketingCampaignAnalyticsCapabilityID, marketingOverviewSnapshotCapabilityID,
		hrCreateOpeningCapabilityID, hrCloseOpeningCapabilityID,
		iamSetModulesCapabilityID, iamRestoreModulesCapabilityID, iamSetModuleConfigCapabilityID,
		iamGetOrgPolicyCapabilityID, iamSetOrgPolicyCapabilityID, iamSetOrgBrandingCapabilityID, iamSetAgentSoulCapabilityID, iamRestoreAgentSoulCapabilityID,
		purchasingListWorkspaceCapabilityID, purchasingListVendorsCapabilityID, purchasingGetPurchaseOrderCapabilityID, purchasingSupplierPerformanceCapabilityID, purchasingPriceHistoryCapabilityID,
		purchasingSupplierStatementCapabilityID,
		signalsListCapabilityID, skillsFindCapabilityID, skillsLoadCapabilityID,
		routinesCreateCapabilityID, routinesListCapabilityID, routinesUpdateCapabilityID,
		routinesDeleteCapabilityID, routinesRunNowCapabilityID,
		analyticsRenderReportCapabilityID, analyticsPipelineByStageCapabilityID,
		analyticsRevenueByMonthCapabilityID, analyticsInvoiceAgingCapabilityID,
		analyticsSalesByCustomerCapabilityID, analyticsStockLevelsCapabilityID,
		analyticsExplainChangeCapabilityID, analyticsAskYourBusinessCapabilityID,
		creatorSubmitProposalCapabilityID, creatorListProposalsCapabilityID, creatorReviewProposalCapabilityID,
		creatorListCapabilityGapsCapabilityID, creatorScaffoldCapabilityID,
		creatorVerifyPluginCapabilityID, creatorPublishListingCapabilityID, creatorRetractListingCapabilityID,
		creatorInstallListingCapabilityID, creatorUninstallListingCapabilityID, creatorListMarketplaceCapabilityID,
		creatorStageCandidateCapabilityID, creatorPromoteCandidateCapabilityID, creatorRollbackCandidateCapabilityID,
		creatorRecordCanaryOutcomeCapabilityID,
		supportStartConversationCapabilityID, supportPostMessageCapabilityID,
		supportListConversationsCapabilityID, supportListTicketsCapabilityID, supportListLibraryCapabilityID, supportReadConversationCapabilityID,
		supportLookupOrderStatusCapabilityID, supportSearchKnowledgeCapabilityID,
		supportEscalateConversationCapabilityID, supportResolveConversationCapabilityID,
		supportReopenConversationCapabilityID, supportCreateTicketCapabilityID,
		supportUpdateTicketCapabilityID, supportSuggestCategoryCapabilityID,
		supportCreateCannedResponseCapabilityID, supportCreateKbArticleCapabilityID,
		supportUpdateChannelSettingsCapabilityID, supportRestoreChannelSettingsCapabilityID,
		createProjectCapabilityID, ProjectBoardReadCapabilityID, ProjectCollectionReadCapabilityID, archiveProjectCapabilityID, createProjectTaskCapabilityID, moveProjectTaskCapabilityID, assignProjectTaskCapabilityID,
		projectRestoreCapabilityID, deleteProjectTaskCapabilityID, restoreProjectTaskCapabilityID, restoreProjectTaskPlacementCapabilityID, restoreProjectTaskAssigneeCapabilityID,
		iamListMembersCapabilityID, iamCreateRoleCapabilityID, iamUpdateRolePermissionsCapabilityID, iamAssignRoleCapabilityID, iamInviteMemberCapabilityID,
		iamCreateSSOConnectionCapabilityID, iamDisableSSOConnectionCapabilityID, iamRestoreSSOConnectionCapabilityID,
		scimProvisionUserCapabilityID, SCIMTokenCreateCapabilityID, SCIMTokenRevokeCapabilityID,
		settingsConfigureAiProviderCapabilityID, settingsRestoreAiProviderCapabilityID, harnessApproveCompositionCapabilityID, harnessListCompositionsCapabilityID:
		return true
	default:
		return false
	}
}

var (
	ErrSessionInvalid = errors.New("authenticated session is no longer valid")
	ErrNotMember      = errors.New("user is not a member of the requested organization")
	ErrScopeMismatch  = errors.New("capability assertion does not match the input")
)

type Result struct {
	OK                 bool            `json:"ok"`
	Data               json.RawMessage `json:"data,omitempty"`
	Error              string          `json:"error,omitempty"`
	PendingApproval    bool            `json:"pendingApproval,omitempty"`
	ApprovalID         string          `json:"approvalId,omitempty"`
	ApprovalRationale  string          `json:"approvalRationale,omitempty"`
	Replayed           bool            `json:"replayed,omitempty"`
	receiptInverseData json.RawMessage
}

// SystemClaims are accepted only by ExecuteSystem, which is an internal
// worker entrypoint and is not represented by an auth-bridge assertion.
type SystemClaims struct {
	OrganizationID       string
	CapabilityID         string
	Permission           string
	IntentID             string
	ApprovedApprovalID   string
	AgentSessionID       string
	JobID                string
	LeaseOwner           string
	FencingToken         int
	LeaseExtensionMillis int
}

type systemJobLease struct {
	jobID        string
	orgID        string
	leaseOwner   string
	fencingToken int
	extensionMS  int
}

const (
	maxSystemEffectDuration       = 2 * time.Minute
	minSystemLeaseExtensionMillis = int((maxSystemEffectDuration + 30*time.Second) / time.Millisecond)
)

type Executor struct {
	pool         dbx.Beginner
	webhookURL   string
	smtpHost     string
	smtpTo       string
	documentsOCR documentsImageParser
}

func NewExecutor(pool dbx.Beginner, webhookURL, smtpHost, smtpTo string) *Executor {
	return &Executor{pool: pool, webhookURL: webhookURL, smtpHost: smtpHost, smtpTo: smtpTo, documentsOCR: newDocumentsImageParserFromEnvironment()}
}

// NewExecutorWithDocumentImageParser configures the document OCR provider
// explicitly while retaining the same governed capability execution path.
func NewExecutorWithDocumentImageParser(
	pool dbx.Beginner,
	webhookURL, smtpHost, smtpTo string,
	parser DocumentImageParser,
) *Executor {
	executor := NewExecutor(pool, webhookURL, smtpHost, smtpTo)
	executor.documentsOCR = parser
	return executor
}

func (e *Executor) Execute(
	ctx context.Context,
	claims authbridge.CapabilityClaims,
	capabilityID string,
	rawInput json.RawMessage,
) (Result, error) {
	return e.execute(ctx, claims, capabilityID, rawInput, false, "", nil)
}

// ExecuteSystem runs a queued capability as the same least-privilege system
// actor used by the TypeScript worker. Actor identity is fixed here, never
// accepted from the caller. The job UUID is the stable receipt intent.
func (e *Executor) ExecuteSystem(ctx context.Context, request SystemClaims, rawInput json.RawMessage) (Result, error) {
	if e == nil || e.pool == nil {
		return Result{}, errors.New("capability executor is unavailable")
	}
	spec, supported := capabilitySpecs[request.CapabilityID]
	if !supportedCapability(request.CapabilityID) || !supported {
		return Result{OK: false, Error: "unknown capability: " + request.CapabilityID}, nil
	}
	if !isUUID(request.OrganizationID) || !isUUID(request.IntentID) || !isUUID(request.JobID) || request.LeaseOwner == "" || len(request.LeaseOwner) > 200 || request.FencingToken < 1 || request.LeaseExtensionMillis < minSystemLeaseExtensionMillis || request.LeaseExtensionMillis > int((5*time.Minute)/time.Millisecond) {
		return Result{}, ErrScopeMismatch
	}
	if request.Permission != spec.permission {
		return Result{}, ErrSystemPermissionMismatch
	}
	if request.ApprovedApprovalID != "" && !isUUID(request.ApprovedApprovalID) {
		return Result{}, ErrScopeMismatch
	}
	if request.AgentSessionID != "" && !isUUID(request.AgentSessionID) {
		return Result{}, ErrScopeMismatch
	}
	ctx, cancel := context.WithTimeout(ctx, maxSystemEffectDuration)
	defer cancel()
	digest, err := InputHash(rawInput)
	if err != nil {
		return Result{}, err
	}
	claims := authbridge.CapabilityClaims{
		Audience:       authbridge.CapabilityExecuteAudience,
		OrganizationID: request.OrganizationID,
		CapabilityID:   request.CapabilityID,
		InputSHA256:    digest,
		ActorType:      "system",
		Permissions:    []string{spec.permission},
		IntentID:       request.IntentID,
		AgentSessionID: request.AgentSessionID,
	}
	lease := &systemJobLease{jobID: request.JobID, orgID: request.OrganizationID, leaseOwner: request.LeaseOwner, fencingToken: request.FencingToken, extensionMS: request.LeaseExtensionMillis}
	return e.execute(ctx, claims, request.CapabilityID, rawInput, true, request.ApprovedApprovalID, lease)
}

var ErrSystemPermissionMismatch = errors.New("system capability permission does not match its declaration")
var ErrSystemJobLeaseLost = errors.New("system capability job lease is no longer owned")

func requireSystemJobLease(ctx context.Context, tx pgx.Tx, lease *systemJobLease) error {
	if lease == nil || !isUUID(lease.jobID) || !isUUID(lease.orgID) || lease.leaseOwner == "" || len(lease.leaseOwner) > 200 || lease.fencingToken < 1 || lease.extensionMS < minSystemLeaseExtensionMillis || lease.extensionMS > int((5*time.Minute)/time.Millisecond) {
		return ErrScopeMismatch
	}
	var id string
	err := tx.QueryRow(ctx, `
		UPDATE public.jobs
		SET lease_expires_at = GREATEST(lease_expires_at, clock_timestamp() + ($5::bigint * interval '1 millisecond'))
		WHERE id = $1::uuid AND org_id = $2::uuid AND status = 'processing'
		  AND lease_owner = $3 AND fencing_token = $4
		  AND lease_expires_at > clock_timestamp()
		RETURNING id::text`, lease.jobID, lease.orgID, lease.leaseOwner, lease.fencingToken, lease.extensionMS).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSystemJobLeaseLost
	}
	return err
}

func (e *Executor) execute(
	ctx context.Context,
	claims authbridge.CapabilityClaims,
	capabilityID string,
	rawInput json.RawMessage,
	system bool,
	approvedApprovalID string,
	lease *systemJobLease,
) (Result, error) {
	return e.executeWithFinalizer(ctx, claims, capabilityID, rawInput, system, approvedApprovalID, nil, lease, false)
}

// ExecuteWithApprovalFinalizer runs an approved action and finalizes its gate in the effect transaction.
func (e *Executor) ExecuteWithApprovalFinalizer(
	ctx context.Context,
	claims authbridge.CapabilityClaims,
	capabilityID string,
	rawInput json.RawMessage,
	finalize func(context.Context, pgx.Tx) error,
) (Result, error) {
	if finalize == nil {
		return Result{}, errors.New("approval finalizer is required")
	}
	return e.executeWithFinalizer(ctx, claims, capabilityID, rawInput, false, "", finalize, nil, false)
}

func (e *Executor) executeWithFinalizer(
	ctx context.Context,
	claims authbridge.CapabilityClaims,
	capabilityID string,
	rawInput json.RawMessage,
	system bool,
	approvedApprovalID string,
	finalize func(context.Context, pgx.Tx) error,
	lease *systemJobLease,
	externalSCIM bool,
) (Result, error) {
	if e == nil || e.pool == nil {
		return Result{}, errors.New("capability executor is unavailable")
	}
	spec, supported := capabilitySpecs[capabilityID]
	if !supportedCapability(capabilityID) || !supported || claims.CapabilityID != capabilityID {
		return Result{OK: false, Error: "unknown capability: " + capabilityID}, nil
	}
	inputDigest, err := InputHash(rawInput)
	if err != nil || inputDigest != claims.InputSHA256 {
		return Result{}, ErrScopeMismatch
	}
	if externalSCIM {
		if system || capabilityID != scimProvisionUserCapabilityID || claims.ActorType != "external" || claims.Subject != "" ||
			claims.ActorID == nil || !isUUID(*claims.ActorID) || claims.AuthSessionID != "" || claims.AgentSessionID != "" ||
			claims.IntentID == "" || claims.IntentID != strings.TrimSpace(claims.IntentID) || len(claims.IntentID) > 160 {
			return Result{}, ErrSessionInvalid
		}
	} else if system {
		if claims.ActorType != "system" || claims.Subject != "" || claims.ActorID != nil || claims.AuthSessionID != "" || (claims.AgentSessionID != "" && !isUUID(claims.AgentSessionID)) || lease == nil || !isUUID(lease.jobID) || lease.orgID != claims.OrganizationID || lease.leaseOwner == "" || len(lease.leaseOwner) > 200 || lease.fencingToken < 1 {
			return Result{}, ErrSessionInvalid
		}
	} else if !isUUID(claims.Subject) || !isUUID(claims.OrganizationID) || claims.ActorID == nil || !isUUID(*claims.ActorID) || *claims.ActorID != claims.Subject {
		return Result{}, ErrSessionInvalid
	}
	if spec.humanOnly && (system || claims.ActorType != "human" || claims.ActorID == nil || *claims.ActorID != claims.Subject || strings.TrimSpace(claims.AuthSessionID) == "") {
		return Result{OK: false, Error: "forbidden: capability requires an authenticated human session"}, nil
	}
	if (capabilityID == saveCustomerViewCapabilityID || capabilityID == restoreCustomerViewCapabilityID) &&
		(system || claims.ActorType != "human" || claims.ActorID == nil || *claims.ActorID != claims.Subject || claims.AuthSessionID == "") {
		return Result{}, ErrSessionInvalid
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	result, executionErr := dbx.WithOrgTx(ctx, e.pool, claims.OrganizationID, func(tx pgx.Tx) (Result, error) {
		if system {
			if err := requireSystemJobLease(ctx, tx, lease); err != nil {
				return Result{}, err
			}
		}
		if externalSCIM {
			if err := verifySCIMActor(ctx, tx, claims, now); err != nil {
				return Result{}, err
			}
		} else if !system {
			if err := verifyIdentity(ctx, tx, claims, now); err != nil {
				return Result{}, err
			}
		}
		if !isUUID(claims.OrganizationID) {
			return Result{}, ErrScopeMismatch
		}
		if system && claims.IntentID == "" {
			return Result{}, ErrScopeMismatch
		}
		if system && claims.AgentSessionID != "" {
			var sessionExists bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM agent_sessions WHERE id=$1::uuid AND org_id=$2::uuid)`, claims.AgentSessionID, claims.OrganizationID).Scan(&sessionExists); err != nil {
				return Result{}, err
			}
			if !sessionExists {
				return Result{}, ErrSessionInvalid
			}
		}

		// Legacy Marketplace listing and verification routes required an
		// authenticated organization member, not the optional Creator module or
		// capability permission. verifyIdentity above preserves the signed session,
		// verified email, and membership checks; agent and system claims retain the
		// declared capability gates.
		legacyMarketplaceHumanAccess := !system && claims.ActorType == "human" &&
			(capabilityID == creatorListMarketplaceCapabilityID || capabilityID == creatorVerifyPluginCapabilityID)
		legacyNotificationSelfAccess := !system && (claims.ActorType == "human" || claims.ActorType == "agent") &&
			(capabilityID == notificationMarkReadCapabilityID || capabilityID == notificationRestoreReadCapabilityID)
		if !legacyMarketplaceHumanAccess && !legacyNotificationSelfAccess {
			enabled, err := isModuleEnabled(ctx, tx, claims.OrganizationID, spec.module)
			if err != nil {
				return Result{}, err
			}
			if !enabled {
				return Result{OK: false, Error: fmt.Sprintf("module %q is disabled for this organization", spec.module)}, nil
			}
		}

		var input any
		switch capabilityID {
		case createCustomerCapabilityID:
			parsed, err := ParseCreateCustomerInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case saveCustomerViewCapabilityID:
			parsed, err := ParseSaveCustomerViewInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case restoreCustomerViewCapabilityID:
			parsed, err := ParseRestoreCustomerViewInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case listCustomersCapabilityID:
			parsed, err := ParseListCustomersInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case crmGetCustomerProfileCapabilityID:
			parsed, err := ParseGetCRMCustomerProfileInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case listCRMCustomerCollectionCapabilityID:
			parsed, err := ParseListCRMCustomerCollectionInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case listCustomerViewsCapabilityID:
			parsed, err := parseListCustomerViewsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			parsed.UserID = claims.ActorID
			input = parsed
		case listDealsCapabilityID:
			parsed, err := ParseListDealsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case documentsListDocsCapabilityID:
			parsed, err := ParseListAuthoredDocsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case documentsListIngestedCapabilityID:
			parsed, err := ParseIngestedDocumentsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case documentsListDocVersionsCapabilityID:
			parsed, err := ParseListDocumentVersionsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case documentsGetDocVersionCapabilityID:
			parsed, err := parseDocumentVersionInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case pipelineReportCapabilityID:
			parsed, err := ParsePipelineReportInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case listTasksCapabilityID:
			parsed, err := ParseListTasksInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case customerTimelineCapabilityID:
			parsed, err := ParseCustomerTimelineInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createDealCapabilityID, moveDealStageCapabilityID, convertLeadCapabilityID, undoLeadConversionCapabilityID, reapplyLeadConversionCapabilityID:
			if (capabilityID == convertLeadCapabilityID || capabilityID == undoLeadConversionCapabilityID || capabilityID == reapplyLeadConversionCapabilityID) && strings.TrimSpace(claims.IntentID) == "" {
				return Result{OK: false, Error: "invalid input: lead conversion requires a durable action intent"}, nil
			}
			parsed, err := parseCRMDealInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createTaskCapabilityID, completeTaskCapabilityID, updateTaskDetailsCapabilityID, restoreTaskDetailsCapabilityID:
			parsed, err := parseCRMTaskInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createQuoteCapabilityID, acceptQuoteCapabilityID, declineQuoteCapabilityID, expireQuoteCapabilityID, listQuotesCapabilityID:
			parsed, err := parseAccountingQuoteInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createRecurringTemplateCapabilityID, pauseRecurringTemplateCapabilityID, resumeRecurringTemplateCapabilityID, listRecurringTemplatesCapabilityID:
			parsed, err := parseAccountingRecurringInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case hrHireEmployeeCapabilityID, hrDeactivateEmployeeCapabilityID, hrListEmployeesCapabilityID, hrUpdateEmployeeStructureCapabilityID:
			parsed, err := parseHREmployeeInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case hrReportCapabilityID:
			parsed, err := ParseHRReportInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case salesCreateOrderCapabilityID, salesCreateOrderFromQuoteCapabilityID, salesUpdateDraftOrderCapabilityID, salesRestoreDraftOrderCapabilityID, salesConfirmOrderCapabilityID, salesDeliverOrderCapabilityID, salesCancelOrderCapabilityID, salesListOrdersCapabilityID:
			parsed, err := parseSalesInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case deactivateCustomerCapabilityID:
			parsed, err := ParseDeactivateCustomerInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case mergeCustomersCapabilityID:
			parsed, err := ParseCustomerMergeInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case restoreCustomerMergeCapabilityID:
			parsed, err := ParseCustomerMergeSnapshotInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case importCustomersCapabilityID:
			if !isZodUUID(claims.IntentID) {
				return Result{OK: false, Error: "invalid input: customer import requires a durable UUID intent"}, nil
			}
			parsed, err := ParseCustomerImportInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case undoCustomerImportCapabilityID:
			if !isZodUUID(claims.IntentID) {
				return Result{OK: false, Error: "invalid input: customer import undo requires a durable UUID intent"}, nil
			}
			parsed, err := ParseCustomerUndoImportInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case restoreImportedCustomersCapabilityID:
			if !isZodUUID(claims.IntentID) {
				return Result{OK: false, Error: "invalid input: customer import restore requires a durable UUID intent"}, nil
			}
			parsed, err := ParseCustomerRestoreImportInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case updateCustomerProfilesCapabilityID:
			parsed, err := ParseCustomerProfileUpdateInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case restoreCustomerProfilesCapabilityID, reapplyCustomerProfilesCapabilityID:
			parsed, err := ParseCustomerProfileSnapshotsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createInvoiceCapabilityID:
			parsed, err := ParseCreateInvoiceInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case recordFxRateCapabilityID:
			parsed, err := ParseRecordFxRateInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case recordPaymentCapabilityID:
			parsed, err := ParseRecordPaymentInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case reversePaymentCapabilityID:
			parsed, err := ParseReversePaymentInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case trialBalanceCapabilityID:
			parsed, err := ParseTrialBalanceInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createProjectCapabilityID:
			parsed, err := ParseCreateProjectInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case ProjectBoardReadCapabilityID:
			parsed, err := ParseProjectBoardInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case ProjectCollectionReadCapabilityID:
			parsed, err := ParseProjectCollectionInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case archiveProjectCapabilityID:
			parsed, err := ParseArchiveProjectInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case projectRestoreCapabilityID:
			parsed, err := ParseRestoreProjectInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createProjectTaskCapabilityID:
			parsed, err := ParseCreateProjectTaskInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case deleteProjectTaskCapabilityID:
			parsed, err := ParseDeleteProjectTaskInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case restoreProjectTaskCapabilityID:
			parsed, err := ParseRestoreProjectTaskInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case moveProjectTaskCapabilityID:
			parsed, err := ParseMoveProjectTaskInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case restoreProjectTaskPlacementCapabilityID:
			parsed, err := ParseRestoreProjectTaskPlacementInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case assignProjectTaskCapabilityID:
			parsed, err := ParseAssignProjectTaskInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case restoreProjectTaskAssigneeCapabilityID:
			parsed, err := ParseRestoreProjectTaskAssigneeInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case submitExpenseClaimCapabilityID, decideExpenseClaimCapabilityID, payExpenseClaimCapabilityID, listExpenseClaimsCapabilityID, listExpensePoliciesCapabilityID, setExpensePolicyCapabilityID:
			parsed, err := parseAccountingExpenseInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createPurchaseOrderCapabilityID:
			parsed, err := ParseCreatePurchaseOrderInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case receiveGoodsCapabilityID:
			parsed, err := ParseReceiveGoodsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case returnGoodsCapabilityID:
			parsed, err := ParseReturnGoodsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createVendorCapabilityID, createBillCapabilityID, payBillCapabilityID, reverseVendorPaymentCapabilityID:
			parsed, err := parsePurchasingBillInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case inventoryAdjustStockCapabilityID, inventoryCreateTransferCapabilityID, inventoryConfirmTransferCapabilityID,
			inventoryCancelTransferCapabilityID, inventoryReverseTransferCapabilityID, inventoryListTransfersCapabilityID:
			parsed, err := parseInventoryStockInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case inventoryCreateCycleCountCapabilityID, inventoryRecordCycleCountsCapabilityID,
			inventoryPostCycleCountCapabilityID, inventoryCancelCycleCountCapabilityID, inventoryListCycleCountsCapabilityID:
			parsed, err := parseInventoryCycleCountInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case posOpenSessionCapabilityID, posCompleteSaleCapabilityID, posCloseSessionCapabilityID, posReturnSaleCapabilityID, posShiftSummaryCapabilityID, posListSessionsCapabilityID:
			parsed, err := parsePosSaleInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case creditNoteCapabilityID, shareInvoiceCapabilityID, generateDueInvoicesCapabilityID, reverseEntryCapabilityID:
			parsed, err := parseAccountingInvoiceOpsInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case addBankAccountCapabilityID, importBankFeedCapabilityID, deleteBankTransactionCapabilityID, matchBankTransactionCapabilityID,
			unmatchBankTransactionCapabilityID, bankReconciliationCapabilityID, excludeBankTransactionCapabilityID,
			unexcludeBankTransactionCapabilityID, bankSummaryCapabilityID, listBankingWorkspaceCapabilityID:
			parsed, err := parseBankingInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case upsertOperationalRecordCapabilityID:
			parsed, err := ParseUpsertOperationalRecordInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case getOperationalRecordCapabilityID:
			parsed, err := ParseGetOperationalRecordInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case listOperationalRecordsCapabilityID:
			parsed, err := ParseListOperationalRecordsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createPurchaseRequestCapabilityID, decidePurchaseRequestCapabilityID, createRfqCapabilityID, recordQuoteCapabilityID,
			selectWinningQuoteCapabilityID, listPurchaseWorkflowCapabilityID:
			parsed, err := parsePurchasingRequestInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case inventoryCreateItemCapabilityID, inventoryUpdateItemCapabilityID, inventoryRestoreItemCapabilityID,
			inventoryArchiveItemCapabilityID, inventoryCreateLocationCapabilityID, inventoryListLocationsCapabilityID,
			inventoryListLocationRecordsCapabilityID, inventoryListItemMetadataCapabilityID,
			inventoryLookupByBarcodeCapabilityID:
			parsed, err := parseInventoryItemInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case inventoryImportItemsCapabilityID, inventoryUndoItemImportCapabilityID, inventoryRestoreItemImportCapabilityID,
			inventoryReserveStockCapabilityID, inventoryReleaseReservationCapabilityID, inventoryListReservationsCapabilityID:
			parsed, err := parseInventoryImportInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createPaymentRunCapabilityID, cancelPaymentRunDraftCapabilityID, restorePaymentRunDraftCapabilityID,
			instructPaymentRunCapabilityID, reversePaymentRunCapabilityID, listPaymentRunsCapabilityID, listPaymentRunBillsCapabilityID:
			parsed, err := parsePurchasingPaymentRunInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case apAgingCapabilityID:
			parsed, err := parsePurchasingAPAgingInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case periodCloseWorkbenchCapabilityID, updatePeriodCloseCheckCapabilityID, restorePeriodCloseCheckCapabilityID,
			closePeriodCapabilityID, reopenPeriodCapabilityID, closeYearCapabilityID:
			parsed, err := parseAccountingPeriodCloseInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case saveBudgetScenarioCapabilityID, undoBudgetScenarioVersionCapabilityID, restoreBudgetScenarioVersionCapabilityID,
			listBudgetScenariosCapabilityID, budgetActualVsPlanCapabilityID:
			parsed, err := parseAccountingBudgetInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createTaxProfileCapabilityID, removeTaxProfileCapabilityID, createTaxCodeCapabilityID,
			archiveTaxCodeCapabilityID, activateTaxCodeCapabilityID, listTaxCodesCapabilityID:
			parsed, err := parseAccountingTaxMasterInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case createTaxReturnCapabilityID, cancelTaxReturnDraftCapabilityID, restoreTaxReturnDraftCapabilityID,
			recordTaxReturnSubmissionCapabilityID, createTaxReturnAmendmentCapabilityID,
			recordTaxReturnAcknowledgmentCapabilityID, fileSalesTaxReturnCapabilityID:
			parsed, err := parseAccountingTaxReturnInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case hrRequestLeaveCapabilityID, hrCancelLeaveCapabilityID, hrDecideLeaveCapabilityID,
			hrLogTimeCapabilityID, hrDecideTimeEntryCapabilityID, hrClockInCapabilityID, hrClockOutCapabilityID,
			hrLeaveBalanceCapabilityID, hrLeaveCalendarCapabilityID, hrTimeReportCapabilityID, hrPendingTimeEntriesCapabilityID:
			parsed, err := parseHRLeaveTimeInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case hrCreatePayrollRunCapabilityID, hrExecutePayrollRunCapabilityID, hrVoidPayrollRunCapabilityID,
			hrReversePayrollPostingCapabilityID, hrAddApplicantCapabilityID, hrMoveApplicantCapabilityID,
			hrHireApplicantCapabilityID, hrListApplicantsCapabilityID:
			parsed, err := parseHRPayrollApplicantInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case billCreditNoteCapabilityID, closePurchaseOrderCapabilityID, listReceiptsCapabilityID:
			parsed, err := parsePurchasingLifecycleInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case inventoryReplenishmentPlanCapabilityID:
			parsed, err := ParseInventoryReplenishmentPlanInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case inventoryPostValuationSummaryCapabilityID, inventoryReverseValuationSummaryCapabilityID,
			inventoryStockReportCapabilityID, inventoryItemHistoryCapabilityID, inventoryListLotsCapabilityID,
			inventoryRebuildStockProjectionsCapabilityID:
			parsed, err := parseInventoryValuationInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case accountingOverviewCapabilityID:
			parsed, err := ParseAccountingOverviewInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case reportCurrencyMetadataCapabilityID, incomeStatementCapabilityID, balanceSheetCapabilityID, listInvoicesCapabilityID, arAgingCapabilityID,
			cashBasisReportCapabilityID, customerStatementCapabilityID, salesTaxReportCapabilityID,
			cashFlowCapabilityID, cashForecastCapabilityID:
			parsed, err := parseAccountingReportInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case unrealizedFxExposureCapabilityID, revalueForeignReceivablesCapabilityID, reversePeriodFxRevaluationCapabilityID:
			parsed, err := parseAccountingFxInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case buildRemindersCapabilityID:
			parsed, err := parseAccountingPolicyInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case manufacturingCreateWorkOrderCapabilityID, manufacturingReleaseWorkOrderCapabilityID,
			manufacturingCompleteWorkOrderCapabilityID, manufacturingCancelWorkOrderCapabilityID,
			manufacturingReverseProductionRunCapabilityID, manufacturingCheckProductionFeasibilityCapabilityID,
			manufacturingWorkOrdersListCapabilityID, manufacturingProduceFromBomCapabilityID:
			parsed, err := parseManufacturingWorkOrderInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case manufacturingDefineBomCapabilityID, manufacturingDeleteBomCapabilityID, manufacturingRestoreBomCapabilityID, manufacturingBomTreeCapabilityID,
			manufacturingBomReportCapabilityID, manufacturingCostPreviewCapabilityID, manufacturingLotTraceCapabilityID,
			manufacturingProductionRunsCapabilityID, manufacturingOverviewReportCapabilityID:
			parsed, err := parseManufacturingBomInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case marketingCreateSegmentCapabilityID, marketingCreateCampaignCapabilityID, marketingSendCampaignCapabilityID,
			marketingCampaignAnalyticsCapabilityID, marketingOverviewSnapshotCapabilityID:
			parsed, err := parseMarketingCampaignInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case hrCreateOpeningCapabilityID, hrCloseOpeningCapabilityID:
			parsed, err := parseHROpeningInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case iamSetModulesCapabilityID, iamRestoreModulesCapabilityID, iamSetModuleConfigCapabilityID,
			iamGetOrgPolicyCapabilityID, iamSetOrgPolicyCapabilityID, iamSetOrgBrandingCapabilityID,
			iamSetAgentSoulCapabilityID, iamRestoreAgentSoulCapabilityID:
			parsed, err := parseIAMOrgSettingsInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case purchasingListWorkspaceCapabilityID, purchasingListVendorsCapabilityID, purchasingGetPurchaseOrderCapabilityID, purchasingSupplierPerformanceCapabilityID, purchasingPriceHistoryCapabilityID,
			purchasingSupplierStatementCapabilityID:
			parsed, err := parsePurchasingReadsInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case signalsListCapabilityID:
			parsed, err := parseSignalsInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case skillsFindCapabilityID, skillsLoadCapabilityID:
			parsed, err := parseSkillsInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case routinesCreateCapabilityID, routinesListCapabilityID, routinesUpdateCapabilityID,
			routinesDeleteCapabilityID, routinesRunNowCapabilityID:
			parsed, err := parseRoutinesInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case analyticsRenderReportCapabilityID, analyticsPipelineByStageCapabilityID,
			analyticsRevenueByMonthCapabilityID, analyticsInvoiceAgingCapabilityID,
			analyticsSalesByCustomerCapabilityID, analyticsStockLevelsCapabilityID,
			analyticsExplainChangeCapabilityID, analyticsAskYourBusinessCapabilityID:
			parsed, err := parseAnalyticsInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case creatorSubmitProposalCapabilityID, creatorListProposalsCapabilityID, creatorReviewProposalCapabilityID,
			creatorListCapabilityGapsCapabilityID, creatorScaffoldCapabilityID,
			creatorVerifyPluginCapabilityID, creatorPublishListingCapabilityID, creatorRetractListingCapabilityID,
			creatorInstallListingCapabilityID, creatorUninstallListingCapabilityID, creatorListMarketplaceCapabilityID,
			creatorStageCandidateCapabilityID, creatorPromoteCandidateCapabilityID, creatorRollbackCandidateCapabilityID,
			creatorRecordCanaryOutcomeCapabilityID:
			parsed, err := parseCreatorInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case supportStartConversationCapabilityID, supportPostMessageCapabilityID,
			supportListConversationsCapabilityID, supportListTicketsCapabilityID, supportListLibraryCapabilityID, supportReadConversationCapabilityID,
			supportLookupOrderStatusCapabilityID, supportSearchKnowledgeCapabilityID,
			supportEscalateConversationCapabilityID, supportResolveConversationCapabilityID,
			supportReopenConversationCapabilityID, supportCreateTicketCapabilityID,
			supportUpdateTicketCapabilityID, supportSuggestCategoryCapabilityID,
			supportCreateCannedResponseCapabilityID, supportCreateKbArticleCapabilityID:
			parsed, err := parseSupportInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case supportUpdateChannelSettingsCapabilityID:
			parsed, err := ParseSupportUpdateChannelSettingsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case supportRestoreChannelSettingsCapabilityID:
			parsed, err := ParseSupportRestoreChannelSettingsInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case iamListMembersCapabilityID, iamCreateRoleCapabilityID, iamUpdateRolePermissionsCapabilityID,
			iamAssignRoleCapabilityID, iamInviteMemberCapabilityID,
			iamCreateSSOConnectionCapabilityID, iamDisableSSOConnectionCapabilityID, iamRestoreSSOConnectionCapabilityID:
			parsed, err := parseIAMInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case scimProvisionUserCapabilityID:
			parsed, err := ParseSCIMProvisionUserInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case SCIMTokenCreateCapabilityID:
			parsed, err := ParseSCIMTokenCreateInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case SCIMTokenRevokeCapabilityID:
			parsed, err := ParseSCIMTokenRevokeInput(rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case settingsConfigureAiProviderCapabilityID, settingsRestoreAiProviderCapabilityID:
			parsed, err := parseSettingsInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case notificationMarkReadCapabilityID, notificationRestoreReadCapabilityID:
			parsed, err := parseNotificationReceiptInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		case harnessApproveCompositionCapabilityID, harnessListCompositionsCapabilityID:
			parsed, err := parseHarnessInput(capabilityID, rawInput)
			if err != nil {
				return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
			}
			input = parsed
		default:
			if _, isDocuments := documentsPermissionFor(capabilityID); isDocuments {
				parsed, err := ParseDocumentsInput(capabilityID, rawInput)
				if err != nil {
					if message, rejected := DocumentsRejectionMessage(err); rejected {
						return Result{OK: false, Error: message}, nil
					}
					return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
				}
				input = parsed
			} else if _, isMessaging := messagingCapabilitySpecs[capabilityID]; isMessaging {
				parsed, err := parseMessagingInput(capabilityID, rawInput)
				if err != nil {
					return Result{OK: false, Error: "invalid input: " + err.Error()}, nil
				}
				input = parsed
			}
		}
		inputHash, err := canonicalInputHash(input)
		if err != nil {
			return Result{}, err
		}
		permissions := map[string]bool{}
		if system || externalSCIM {
			permissions[spec.permission] = true
		} else {
			permissions, err = effectivePermissions(ctx, tx, claims)
			if err != nil {
				return Result{}, err
			}
		}
		legacyHarnessAdminInspection := !system && !externalSCIM && capabilityID == harnessListCompositionsCapabilityID && claims.ActorType == "human" && permissions["iam.admin"]
		if !legacyMarketplaceHumanAccess && !legacyNotificationSelfAccess && !legacyHarnessAdminInspection && !permissions["*"] && !permissions[spec.permission] {
			return Result{OK: false, Error: "forbidden: missing permission: " + spec.permission}, nil
		}

		intentKey := ""
		automaticSCIMIntent := externalSCIM && isSCIMAutomaticIntent(claims.IntentID, *claims.ActorID)
		if automaticSCIMIntent {
			resolvedIntentID, err := resolveSCIMAutomaticIntentID(ctx, tx, claims, rawInput)
			if err != nil {
				return Result{}, err
			}
			claims.IntentID = resolvedIntentID
		}
		if claims.IntentID != "" {
			intentKey = claims.OrganizationID + ":" + claims.IntentID
			if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))`, claims.OrganizationID, claims.IntentID); err != nil {
				return Result{}, err
			}
			prior, found, err := loadReceipt(ctx, tx, claims.OrganizationID, intentKey)
			if err != nil {
				return Result{}, err
			}
			if found {
				if prior.CapabilityID != capabilityID {
					return Result{OK: false, Error: "action intent conflict: key already used for " + prior.CapabilityID}, nil
				}
				if prior.InputHash != inputHash {
					return Result{OK: false, Error: "action intent conflict: same action key used with a different payload"}, nil
				}
				if capabilityID == importCustomersCapabilityID || capabilityID == undoCustomerImportCapabilityID || capabilityID == restoreImportedCustomersCapabilityID {
					if err := validateCustomerImportReceiptReplay(ctx, tx, claims, capabilityID, input, prior); err != nil {
						return Result{OK: false, Error: err.Error()}, nil
					}
				}
				return Result{OK: prior.OK, Data: prior.Data, Error: prior.Error, Replayed: true}, nil
			}
			approval, found, err := loadApprovalByIntent(ctx, tx, claims.OrganizationID, claims.IntentID)
			if err != nil {
				return Result{}, err
			}
			if found {
				if approval.CapabilityID != capabilityID {
					return Result{OK: false, Error: "action intent conflict: key already used for " + approval.CapabilityID}, nil
				}
				if approval.InputHash != inputHash {
					return Result{OK: false, Error: "action intent conflict: same action key used with a different payload"}, nil
				}
				if approvedApprovalID != "" {
					if approval.ID != approvedApprovalID || approval.Status != "approved" && approval.Status != "executing" {
						return Result{OK: false, Error: approvalVerificationError}, nil
					}
				} else if finalize != nil && approval.Status == "executing" {
					// The approver has claimed this exact approval in this transaction.
				} else {
					switch approval.Status {
					case "pending", "executing", "approved":
						return Result{OK: false, PendingApproval: true, ApprovalID: approval.ID, ApprovalRationale: approval.Rationale, Error: "pending human approval"}, nil
					case "executed":
						return Result{OK: false, Error: "action intent already completed; reload the current record"}, nil
					case "rejected", "expired", "failed":
						return Result{OK: false, Error: "approval " + approval.Status + "; use a new action intent to try again"}, nil
					default:
						return Result{OK: false, Error: "approval state is unavailable; reload the current record"}, nil
					}
				}
			}
		}

		approvalRequired := false
		rationale := "within policy"
		// The legacy mark-read endpoint has no approval handshake, so preserve its immediate response.
		if !legacyNotificationSelfAccess {
			approvalRequired, rationale, err = requiresApproval(ctx, tx, claims, capabilityID, spec, input)
			if err != nil {
				return Result{}, err
			}
		}
		if system && approvalRequired && approvedApprovalID == "" && spec.risk == "money" {
			return Result{OK: false, Error: "system money actions require a verified human approval"}, nil
		}
		if system && approvalRequired && approvedApprovalID != "" {
			valid, err := verifySystemApproval(ctx, tx, claims.OrganizationID, capabilityID, approvedApprovalID, inputHash, now)
			if err != nil {
				return Result{}, err
			}
			if !valid {
				return Result{OK: false, Error: approvalVerificationError}, nil
			}
		}
		if approvalRequired {
			if spec.oneTimeOutput {
				return Result{OK: false, Error: "one-time secret output cannot be deferred for approval"}, nil
			}
			if approvedApprovalID == "" {
				if finalize == nil {
					approvalID, err := e.requestApproval(ctx, tx, claims, capabilityID, spec.risk, input, inputHash, rationale, now)
					if err != nil {
						return Result{}, err
					}
					return Result{OK: false, PendingApproval: true, ApprovalID: approvalID, ApprovalRationale: rationale, Error: "pending human approval"}, nil
				}
			} else {
				payload, err := marshalJS(struct {
					CapabilityID string `json:"capabilityId"`
					ApprovalID   string `json:"approvalId"`
				}{CapabilityID: capabilityID, ApprovalID: approvedApprovalID})
				if err != nil {
					return Result{}, err
				}
				capID := capabilityID
				if _, _, err := ledger.AppendTx(ctx, tx, ledger.AppendEvent{
					OrgID: claims.OrganizationID, ActorType: claims.ActorType, ActorID: claims.ActorID,
					Kind: "approval.granted", CapabilityID: &capID, Payload: payload, OccurredAt: now,
				}); err != nil {
					return Result{}, err
				}
			}
		}
		var data json.RawMessage
		var receiptInverseData json.RawMessage
		var committedParseFailure *documentsCommittedParseFailure
		switch parsed := input.(type) {
		case CreatorSubmitProposalInput:
			output, err := creatorSubmitProposal(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorListProposalsInput:
			output, err := creatorListProposals(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorReviewProposalInput:
			output, err := creatorReviewProposal(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorListCapabilityGapsInput:
			output, err := creatorListCapabilityGaps(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorScaffoldInput:
			output, err := creatorScaffoldCapability(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorVerifyPluginInput:
			output, err := creatorVerifyPluginCapability(ctx, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorPublishListingInput:
			output, err := creatorPublishListing(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorRetractListingInput:
			output, err := creatorRetractListing(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorInstallListingInput:
			if capabilityID == creatorUninstallListingCapabilityID {
				output, err := creatorUninstallListing(ctx, tx, claims.OrganizationID, CreatorUninstallListingInput{ListingID: parsed.ListingID})
				if err != nil {
					return Result{}, err
				}
				data, err = marshalJS(output)
			} else {
				output, err := creatorInstallListing(ctx, tx, claims.OrganizationID, parsed)
				if err != nil {
					return Result{}, err
				}
				data, err = marshalJS(output)
			}
		case CreatorListMarketplaceInput:
			output, err := creatorListMarketplace(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorStageCandidateInput:
			output, err := creatorStageCandidate(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorPromoteCandidateInput:
			output, err := creatorPromoteCandidate(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorRollbackCandidateInput:
			output, err := creatorRollbackCandidate(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatorRecordCanaryOutcomeInput:
			output, err := creatorRecordCanaryOutcome(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMListMembersInput:
			output, err := iamListMembers(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMCreateRoleInput:
			output, err := iamCreateRole(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMUpdateRolePermissionsInput:
			output, err := iamUpdateRolePermissions(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMAssignRoleInput:
			output, err := iamAssignRole(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMInviteMemberInput:
			output, err := iamInviteMember(ctx, tx, claims, now, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMCreateSSOConnectionInput:
			output, err := iamCreateSSOConnection(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMSSOConnectionIDInput:
			var output IAMSSOConnectionOutput
			if claims.CapabilityID == iamDisableSSOConnectionCapabilityID {
				output, err = iamDisableSSOConnection(ctx, tx, claims.OrganizationID, parsed)
			} else {
				output, err = iamRestoreSSOConnection(ctx, tx, claims.OrganizationID, parsed)
			}
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SCIMProvisionUserInput:
			output, err := scimProvisionUser(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SCIMTokenCreateInput:
			output, err := createSCIMToken(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SCIMTokenRevokeInput:
			output, err := revokeSCIMToken(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SettingsConfigureAiProviderInput:
			output, err := settingsConfigureAiProvider(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SettingsRestoreAiProviderInput:
			output, err := settingsRestoreAiProvider(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportUpdateChannelSettingsInput:
			output, err := supportUpdateChannelSettings(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportRestoreChannelSettingsInput:
			output, err := supportRestoreChannelSettings(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HarnessApproveCompositionInput:
			output, err := harnessApproveComposition(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HarnessListCompositionsInput:
			output, err := harnessListCompositions(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case DocumentsInput:
			documentsCtx := withDocumentsImageParser(ctx, e.documentsOCR)
			executed, err := executeDocumentsCapability(documentsCtx, tx, claims, capabilityID, parsed, now)
			if err != nil {
				if failure, isCommittedParseFailure := err.(*documentsCommittedParseFailure); isCommittedParseFailure {
					committedParseFailure = failure
					data = failure.data
				} else if message, rejected := DocumentsRejectionMessage(err); rejected {
					return Result{OK: false, Error: message}, nil
				} else {
					return Result{}, err
				}
			} else {
				data = executed
			}
		case MessagingSendMessageInput:
			output, err := messagingSendMessage(ctx, tx, claims.OrganizationID, claims.ActorType, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingListConversationsInput:
			output, err := messagingListConversations(ctx, tx, claims.OrganizationID, claims.ActorID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingReadMessagesInput:
			output, err := messagingReadMessages(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingSearchMessagesInput:
			output, err := messagingSearchMessages(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case notificationReceiptInput:
			output, err := markNotificationRead(ctx, tx, claims.OrganizationID, claims.Subject, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case notificationRestoreReceiptInput:
			output, err := restoreNotificationRead(ctx, tx, claims.OrganizationID, claims.Subject, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingListPeopleInput:
			output, err := messagingListPeople(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingCreateConversationInput:
			output, err := messagingCreateConversation(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingUpdateConversationInput:
			output, err := messagingUpdateConversation(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingArchiveConversationInput:
			output, err := messagingArchiveConversation(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingConversationIDInput:
			// delete and leave share one parsed shape, so branch on the id.
			if capabilityID == messagingDeleteConversationCapabilityID {
				output, err := messagingDeleteConversation(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
				if err != nil {
					return Result{}, err
				}
				data, err = marshalJS(output)
				break
			}
			output, err := messagingLeaveConversation(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingAddMemberInput:
			output, err := messagingAddMember(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingEditMessageInput:
			output, err := messagingEditMessage(ctx, tx, claims.OrganizationID, claims.ActorType, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingRestoreMessageEditInput:
			output, err := messagingRestoreMessageEdit(ctx, tx, claims.OrganizationID, claims.ActorType, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingDeleteMessageInput:
			output, err := messagingDeleteMessage(ctx, tx, claims.OrganizationID, claims.ActorType, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingRestoreMessageDeleteInput:
			output, err := messagingRestoreMessageDelete(ctx, tx, claims.OrganizationID, claims.ActorType, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingAdvanceReadCursorInput:
			output, err := messagingAdvanceReadCursor(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingRestoreReadCursorInput:
			output, err := messagingRestoreReadCursor(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingMessageReactionInput:
			if capabilityID == messagingSetMessageReactionCapabilityID {
				output, err := messagingSetMessageReaction(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
				if err != nil {
					return Result{}, err
				}
				data, err = marshalJS(output)
				break
			}
			output, err := messagingRestoreMessageReaction(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingMessagePinInput:
			if capabilityID == messagingSetMessagePinCapabilityID {
				output, err := messagingSetMessagePin(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
				if err != nil {
					return Result{}, err
				}
				data, err = marshalJS(output)
				break
			}
			output, err := messagingRestoreMessagePin(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingUpdateConversationPresenceInput:
			output, err := messagingUpdateConversationPresence(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingRestoreConversationPresenceInput:
			output, err := messagingRestoreConversationPresence(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingUploadMessageAttachmentInput:
			output, err := messagingUploadMessageAttachment(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MessagingDeletePendingAttachmentInput:
			output, err := messagingDeletePendingAttachment(ctx, tx, claims.OrganizationID, claims.ActorID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateCustomerInput:
			output, err := createCustomer(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SaveCustomerViewInput:
			output, err := saveCustomerView(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RestoreCustomerViewInput:
			output, err := restoreCustomerView(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case GetCRMCustomerProfileInput:
			output, err := getCRMCustomerProfile(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListCustomersInput:
			output, err := listCustomers(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListCRMCustomerCollectionInput:
			output, err := listCRMCustomerCollection(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListCustomerViewsInput:
			output, err := listCustomerViews(ctx, tx, claims.OrganizationID, parsed.UserID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListDealsInput:
			output, err := listDeals(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PipelineReportInput:
			output, err := pipelineReport(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListTasksInput:
			output, err := listTasks(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CustomerTimelineInput:
			output, err := customerTimeline(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateDealInput:
			output, err := createDeal(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MoveDealStageInput:
			output, err := moveDealStage(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ConvertLeadInput:
			output, snapshot, err := convertLead(ctx, tx, claims.OrganizationID, claims.IntentID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
			if err == nil {
				receiptInverseData, err = marshalJS(snapshot)
			}
		case UndoLeadConversionInput:
			output, snapshot, err := undoLeadConversion(ctx, tx, claims.OrganizationID, claims.IntentID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
			if err == nil {
				receiptInverseData, err = marshalJS(snapshot)
			}
		case ReapplyLeadConversionInput:
			output, err := reapplyLeadConversion(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateTaskInput:
			output, err := createTask(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CompleteTaskInput:
			output, err := completeTask(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case UpdateTaskDetailsInput:
			output, err := updateTaskDetails(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateQuoteInput:
			output, err := createQuote(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AcceptQuoteInput:
			output, err := acceptQuote(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case DeclineQuoteInput:
			output, err := declineQuote(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ExpireQuoteInput:
			output, err := expireQuote(ctx, tx, claims.OrganizationID, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListQuotesInput:
			output, err := listQuotes(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateRecurringTemplateInput:
			output, err := createRecurringTemplate(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PauseRecurringTemplateInput:
			output, err := pauseRecurringTemplate(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ResumeRecurringTemplateInput:
			output, err := resumeRecurringTemplate(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListRecurringTemplatesInput:
			output, err := listRecurringTemplates(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRHireEmployeeInput:
			output, err := hrHireEmployee(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRDeactivateEmployeeInput:
			output, err := hrDeactivateEmployee(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRListEmployeesInput:
			output, err := hrListEmployees(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRReportInput:
			output, err := hrReport(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRUpdateEmployeeStructureInput:
			output, err := hrUpdateEmployeeStructure(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SalesCreateOrderFromQuoteInput:
			output, err := salesCreateOrderFromQuote(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SalesCreateOrderInput:
			output, err := salesCreateOrder(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SalesUpdateDraftOrderInput:
			output, err := salesUpdateDraftOrder(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SalesConfirmOrderInput:
			output, err := salesConfirmOrder(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SalesDeliverOrderInput:
			output, err := salesDeliverOrder(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SalesCancelOrderInput:
			output, err := salesCancelOrder(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SalesListOrdersInput:
			output, err := salesListOrders(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListAuthoredDocsInput:
			output, err := listAuthoredDocs(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IngestedDocumentsInput:
			output, err := readIngestedDocuments(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				if errors.Is(err, ErrIngestedDocumentNotFound) {
					return Result{OK: false, Error: ErrIngestedDocumentNotFound.Error()}, nil
				}
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListDocumentVersionsInput:
			output, err := listDocumentVersions(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case DocumentVersionIDInput:
			output, err := getDocumentVersion(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				if errors.Is(err, ErrDocumentVersionNotFound) {
					return Result{OK: false, Error: fmt.Sprintf("no version %d", parsed.Version)}, nil
				}
				return Result{}, err
			}
			data, err = marshalJS(output)
		case DeactivateCustomerInput:
			output, err := deactivateCustomer(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CustomerMergeInput, CustomerMergeSnapshotInput, CustomerImportInput, CustomerUndoImportInput, CustomerRestoreImportInput:
			output, err := executeCustomerMergeCapability(ctx, tx, claims, capabilityID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CustomerProfileUpdateInput:
			output, err := updateCustomerProfiles(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CustomerProfileSnapshotsInput:
			output, err := applyCustomerProfileSnapshots(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateInvoiceInput:
			output, err := createInvoice(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RecordFxRateInput:
			output, err := recordFxRate(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RecordPaymentInput:
			output, err := recordPayment(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ReversePaymentInput:
			output, err := reversePayment(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case TrialBalanceInput:
			output, err := trialBalance(ctx, tx, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SubmitExpenseClaimInput:
			output, err := submitExpenseClaim(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case DecideExpenseClaimInput:
			output, err := decideExpenseClaim(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PayExpenseClaimInput:
			output, err := payExpenseClaim(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListExpenseClaimsInput:
			output, err := listExpenseClaims(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListExpensePoliciesInput:
			output, err := listExpensePolicies(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SetExpensePolicyInput:
			output, err := setExpensePolicy(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateVendorInput:
			output, err := createVendor(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatePurchaseOrderInput:
			output, err := createPurchaseOrder(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ReceiveGoodsInput:
			output, err := receiveGoods(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ReturnGoodsInput:
			output, err := returnGoods(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateBillInput:
			output, err := createBill(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PayBillInput:
			output, err := payBill(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ReverseVendorPaymentInput:
			output, err := reverseVendorPayment(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryAdjustStockInput:
			output, err := inventoryAdjustStock(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryCreateTransferInput:
			output, err := inventoryCreateTransfer(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryConfirmTransferInput:
			output, err := inventoryConfirmTransfer(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryCancelTransferInput:
			output, err := inventoryCancelTransfer(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryReverseTransferInput:
			output, err := inventoryReverseTransfer(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryListTransfersInput:
			output, err := inventoryListTransfers(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryCreateCycleCountInput:
			output, err := inventoryCreateCycleCount(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryRecordCycleCountsInput:
			output, err := inventoryRecordCycleCounts(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryPostCycleCountInput:
			output, err := inventoryPostCycleCount(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryCancelCycleCountInput:
			output, err := inventoryCancelCycleCount(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryListCycleCountsInput:
			output, err := inventoryListCycleCounts(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PosOpenSessionInput:
			output, err := posOpenSession(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PosCompleteSaleInput:
			output, err := posCompleteSale(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PosCloseSessionInput:
			output, err := posCloseSession(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PosReturnSaleInput:
			output, err := posReturnSale(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PosListSessionsInput:
			output, err := posListSessions(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PosShiftSummaryInput:
			output, err := posShiftSummary(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateProjectInput:
			output, err := createProject(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ProjectBoardInput:
			output, err := listProjectBoard(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ProjectCollectionInput:
			output, err := listProjectCollection(ctx, tx, claims.OrganizationID, parsed.Status)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ArchiveProjectInput:
			output, err := archiveProject(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RestoreProjectInput:
			output, err := restoreProject(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateProjectTaskInput:
			output, err := createProjectTask(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case DeleteProjectTaskInput:
			output, err := deleteProjectTask(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RestoreProjectTaskInput:
			output, err := restoreProjectTask(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MoveProjectTaskInput:
			output, err := moveProjectTask(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RestoreProjectTaskPlacementInput:
			output, err := restoreProjectTaskPlacement(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AssignProjectTaskInput:
			output, err := assignProjectTask(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RestoreProjectTaskAssigneeInput:
			output, err := restoreProjectTaskAssignee(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreditNoteInput:
			output, err := executeCreditNote(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ShareInvoiceInput:
			output, err := executeShareInvoice(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case GenerateDueInvoicesInput:
			output, err := executeGenerateDueInvoices(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ReverseEntryInput:
			output, err := executeReverseEntry(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AddBankAccountInput:
			output, err := addBankAccount(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ImportBankFeedInput:
			output, err := importBankFeed(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case DeleteBankTransactionInput:
			output, err := deleteBankTransaction(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MatchBankTransactionInput:
			output, err := matchBankTransaction(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case UnmatchBankTransactionInput:
			output, err := unmatchBankTransaction(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case BankReconciliationInput:
			output, err := bankReconciliation(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ExcludeBankTransactionInput:
			output, err := excludeBankTransaction(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case UnexcludeBankTransactionInput:
			output, err := unexcludeBankTransaction(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case BankSummaryInput:
			output, err := bankSummary(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListBankingWorkspaceInput:
			output, err := listBankingWorkspace(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatePurchaseRequestInput:
			output, err := createPurchaseRequest(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case DecidePurchaseRequestInput:
			output, err := decidePurchaseRequest(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateRfqInput:
			output, err := createRfq(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RecordQuoteInput:
			output, err := recordQuote(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case UpsertOperationalRecordInput:
			output, err := upsertOperationalRecord(ctx, tx, claims.OrganizationID, claims.ActorID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case GetOperationalRecordInput:
			output, err := getOperationalRecord(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListOperationalRecordsInput:
			output, err := listOperationalRecords(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SelectWinningQuoteInput:
			output, err := selectWinningQuote(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListPurchaseWorkflowInput:
			output, err := listPurchaseWorkflow(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryCreateItemInput:
			output, err := inventoryCreateItem(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryItemPatchInput:
			output, err := inventoryUpdateItem(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryArchiveItemInput:
			output, err := inventoryArchiveItem(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryCreateLocationInput:
			output, err := inventoryCreateLocation(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryListLocationsInput:
			output, err := inventoryListLocations(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryListLocationRecordsInput:
			output, err := inventoryListLocationRecords(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryListItemMetadataInput:
			output, err := inventoryListItemMetadata(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryLookupByBarcodeInput:
			output, err := inventoryLookupByBarcode(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryImportItemsInput:
			output, err := inventoryImportItems(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryUndoItemImportInput:
			output, err := inventoryUndoItemImport(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryRestoreItemImportInput:
			output, err := inventoryRestoreItemImport(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryReserveStockInput:
			output, err := inventoryReserveStock(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryReleaseReservationInput:
			output, err := inventoryReleaseReservation(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryListReservationsInput:
			output, err := inventoryListReservations(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreatePaymentRunInput:
			output, err := createPaymentRun(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PaymentRunIDInput:
			var output any
			var execErr error
			switch capabilityID {
			case restorePaymentRunDraftCapabilityID:
				output, execErr = restorePaymentRunDraft(ctx, tx, claims.OrganizationID, parsed)
			case instructPaymentRunCapabilityID:
				output, execErr = instructPaymentRun(ctx, tx, claims, parsed, now)
			default:
				output, execErr = cancelPaymentRunDraft(ctx, tx, claims.OrganizationID, parsed)
			}
			if execErr != nil {
				return Result{}, execErr
			}
			data, err = marshalJS(output)
		case ReversePaymentRunInput:
			output, err := reversePaymentRun(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListPaymentRunsInput:
			output, err := listPaymentRuns(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListPaymentRunBillsInput:
			output, err := listPaymentRunBills(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case APAgingInput:
			output, err := purchasingAPAging(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ClosePeriodInput:
			var output any
			var execErr error
			switch capabilityID {
			case periodCloseWorkbenchCapabilityID:
				output, execErr = periodCloseWorkbench(ctx, tx, claims.OrganizationID, parsed)
			case reopenPeriodCapabilityID:
				output, execErr = reopenPeriod(ctx, tx, claims.OrganizationID, parsed)
			case revalueForeignReceivablesCapabilityID:
				output, execErr = executeRevalueForeignReceivables(ctx, tx, claims, parsed, now)
			default:
				output, execErr = closePeriod(ctx, tx, claims, parsed)
			}
			if execErr != nil {
				return Result{}, execErr
			}
			data, err = marshalJS(output)
		case PeriodCloseCheckInput:
			output, err := persistPeriodCloseCheck(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CloseYearInput:
			output, err := closeYear(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SaveBudgetScenarioInput:
			output, err := saveBudgetScenario(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case BudgetScenarioVersionInput:
			var output any
			var execErr error
			if capabilityID == restoreBudgetScenarioVersionCapabilityID {
				output, execErr = restoreBudgetScenarioVersion(ctx, tx, claims.OrganizationID, parsed)
			} else {
				output, execErr = undoBudgetScenarioVersion(ctx, tx, claims.OrganizationID, parsed)
			}
			if execErr != nil {
				return Result{}, execErr
			}
			data, err = marshalJS(output)
		case ListBudgetScenariosInput:
			output, err := listBudgetScenarios(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case BudgetActualVsPlanInput:
			output, err := budgetActualVsPlan(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateTaxProfileInput:
			output, err := executeCreateTaxProfile(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RemoveTaxProfileInput:
			output, err := executeRemoveTaxProfile(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateTaxCodeInput:
			output, err := executeCreateTaxCode(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ArchiveTaxCodeInput:
			output, err := executeArchiveTaxCode(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ActivateTaxCodeInput:
			output, err := executeActivateTaxCode(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListTaxCodesInput:
			output, err := listTaxCodes(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CreateTaxReturnInput:
			output, err := executeCreateTaxReturn(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case TaxReturnIDInput:
			var output any
			var execErr error
			switch capabilityID {
			case cancelTaxReturnDraftCapabilityID:
				output, execErr = executeCancelTaxReturnDraft(ctx, tx, claims, parsed, now)
			case restoreTaxReturnDraftCapabilityID:
				output, execErr = executeRestoreTaxReturnDraft(ctx, tx, claims, parsed, now)
			case createTaxReturnAmendmentCapabilityID:
				output, execErr = executeCreateTaxReturnAmendment(ctx, tx, claims, parsed, now)
			default:
				output, execErr = executeFileSalesTaxReturn(ctx, tx, claims, parsed, now)
			}
			if execErr != nil {
				return Result{}, execErr
			}
			data, err = marshalJS(output)
		case RecordTaxReturnSubmissionInput:
			output, err := executeRecordTaxReturnSubmission(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RecordTaxReturnAcknowledgmentInput:
			output, err := executeRecordTaxReturnAcknowledgment(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRRequestLeaveInput:
			output, err := hrRequestLeave(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRCancelLeaveInput:
			output, err := hrCancelLeave(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRDecideLeaveInput:
			output, err := hrDecideLeave(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRLogTimeInput:
			output, err := hrLogTime(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRDecideTimeEntryInput:
			output, err := hrDecideTimeEntry(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRClockInInput:
			output, err := hrClockIn(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRClockOutInput:
			output, err := hrClockOut(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRLeaveBalanceInput:
			output, err := hrLeaveBalance(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRLeaveCalendarInput:
			output, err := hrLeaveCalendar(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRTimeReportInput:
			output, err := hrTimeReport(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRPendingTimeEntriesInput:
			output, err := hrPendingTimeEntries(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRCreatePayrollRunInput:
			output, err := hrCreatePayrollRun(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				if errors.Is(err, ErrHRPayrollActionRejected) {
					return Result{OK: false, Error: err.Error()}, nil
				}
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRExecutePayrollRunInput:
			output, err := hrExecutePayrollRun(ctx, tx, claims, parsed, now)
			if err != nil {
				if errors.Is(err, ErrHRPayrollActionRejected) {
					return Result{OK: false, Error: err.Error()}, nil
				}
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRVoidPayrollRunInput:
			output, err := hrVoidPayrollRun(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				if errors.Is(err, ErrHRPayrollActionRejected) {
					return Result{OK: false, Error: err.Error()}, nil
				}
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRReversePayrollPostingInput:
			output, err := hrReversePayrollPosting(ctx, tx, claims, parsed, now)
			if err != nil {
				if errors.Is(err, ErrHRPayrollActionRejected) {
					return Result{OK: false, Error: err.Error()}, nil
				}
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRAddApplicantInput:
			output, err := hrAddApplicant(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRMoveApplicantInput:
			output, err := hrMoveApplicant(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRHireApplicantInput:
			output, err := hrHireApplicant(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRListApplicantsInput:
			output, err := hrListApplicants(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case BillCreditNoteInput:
			output, err := purchasingBillCreditNote(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ClosePurchaseOrderInput:
			output, err := closePurchaseOrder(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListReceiptsInput:
			output, err := listReceipts(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryPostValuationSummaryInput:
			output, err := inventoryPostValuationSummary(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryReverseValuationSummaryInput:
			output, err := inventoryReverseValuationSummary(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryStockReportInput:
			output, err := inventoryStockReport(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryReplenishmentPlanInput:
			output, err := inventoryReplenishmentPlan(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryItemHistoryInput:
			output, err := inventoryItemHistory(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryListLotsInput:
			output, err := inventoryListLots(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case InventoryRebuildStockProjectionsInput:
			output, err := inventoryRebuildStockProjections(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ReportCurrencyMetadataInput:
			output, err := reportCurrencyMetadata(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IncomeStatementInput:
			output, err := incomeStatement(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case BalanceSheetInput:
			output, err := balanceSheet(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ListInvoicesInput:
			output, err := listInvoices(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ArAgingInput:
			output, err := arAging(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AccountingOverviewInput:
			output, err := accountingOverview(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CashBasisReportInput:
			output, err := cashBasisReport(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CustomerStatementInput:
			output, err := customerStatement(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SalesTaxReportInput:
			output, err := salesTaxReport(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CashFlowInput:
			output, err := cashFlow(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case CashForecastInput:
			output, err := cashForecast(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case UnrealizedFxExposureInput:
			output, err := executeUnrealizedFxExposure(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ReversePeriodFxRevaluationInput:
			output, err := executeReversePeriodFxRevaluation(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case BuildRemindersInput:
			output, err := buildReminders(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingCreateWorkOrderInput:
			output, err := manufacturingCreateWorkOrder(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingWorkOrderIDInput:
			var output any
			var execErr error
			if capabilityID == manufacturingReleaseWorkOrderCapabilityID {
				output, execErr = manufacturingReleaseWorkOrder(ctx, tx, claims.OrganizationID, parsed, now)
			} else {
				output, execErr = manufacturingCancelWorkOrder(ctx, tx, claims.OrganizationID, parsed, now)
			}
			if execErr != nil {
				return Result{}, execErr
			}
			data, err = marshalJS(output)
		case ManufacturingCompleteWorkOrderInput:
			output, err := manufacturingCompleteWorkOrder(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingRunRefInput:
			output, err := manufacturingReverseProductionRun(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingCheckProductionFeasibilityInput:
			output, err := manufacturingCheckProductionFeasibility(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingWorkOrdersListInput:
			output, err := manufacturingWorkOrdersList(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingProduceFromBomInput:
			output, err := manufacturingProduceFromBom(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingDefineBomInput:
			output, err := manufacturingDefineBom(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingDeleteBomInput:
			output, err := manufacturingDeleteBom(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingRestoreBomInput:
			output, err := manufacturingRestoreBom(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingBomTreeInput:
			output, err := manufacturingBomTree(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingBomReportInput:
			output, err := manufacturingBomReport(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingCostPreviewInput:
			output, err := manufacturingCostPreview(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingLotTraceInput:
			output, err := manufacturingLotTrace(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingProductionRunsInput:
			output, err := manufacturingProductionRuns(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case ManufacturingOverviewReportInput:
			output, err := manufacturingOverviewReport(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MarketingCreateSegmentInput:
			output, err := marketingCreateSegment(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MarketingCreateCampaignInput:
			output, err := marketingCreateCampaign(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MarketingSendCampaignInput:
			output, err := marketingSendCampaign(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MarketingCampaignAnalyticsInput:
			output, err := marketingCampaignAnalytics(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case MarketingOverviewSnapshotInput:
			output, err := marketingOverviewSnapshot(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRCreateOpeningInput:
			output, err := hrCreateOpening(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case HRCloseOpeningInput:
			output, err := hrCloseOpening(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMModulesInput:
			var output any
			var execErr error
			if capabilityID == iamRestoreModulesCapabilityID {
				output, execErr = iamRestoreModules(ctx, tx, claims.OrganizationID, parsed)
			} else {
				output, execErr = iamSetModules(ctx, tx, claims.OrganizationID, parsed)
			}
			if execErr != nil {
				return Result{}, execErr
			}
			data, err = marshalJS(output)
		case IAMSetModuleConfigInput:
			output, err := iamSetModuleConfig(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMGetOrgPolicyInput:
			output, err := iamGetOrgPolicy(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMSetOrgPolicyInput:
			output, err := iamSetOrgPolicy(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMSetOrgBrandingInput:
			output, err := iamSetOrgBranding(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case IAMSetAgentSoulInput:
			output, err := iamSetAgentSoul(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PurchasingListWorkspaceInput:
			output, err := purchasingListWorkspace(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PurchasingListVendorsInput:
			output, err := purchasingListVendors(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PurchasingGetPurchaseOrderInput:
			output, err := purchasingGetPurchaseOrder(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PurchasingSupplierPerformanceInput:
			output, err := purchasingSupplierPerformance(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PurchasingPriceHistoryInput:
			output, err := purchasingPriceHistory(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case PurchasingSupplierStatementInput:
			output, err := purchasingSupplierStatement(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SignalsListInput:
			output, err := signalsList(ctx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SkillsFindInput:
			output, err := skillsFind(parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SkillsLoadInput:
			output, err := skillsLoad(parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RoutinesCreateInput:
			output, err := routinesCreate(ctx, tx, claims, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RoutinesListInput:
			output, err := routinesList(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RoutinesUpdateInput:
			output, err := routinesUpdate(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RoutinesDeleteInput:
			output, err := routinesDelete(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case RoutinesRunNowInput:
			output, err := routinesRunNow(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AnalyticsRenderReportInput:
			output, err := analyticsRenderReport(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AnalyticsPipelineByStageInput:
			output, err := analyticsPipelineByStage(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AnalyticsRevenueByMonthInput:
			output, err := analyticsRevenueByMonth(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AnalyticsInvoiceAgingInput:
			output, err := analyticsInvoiceAging(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AnalyticsSalesByCustomerInput:
			output, err := analyticsSalesByCustomer(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AnalyticsStockLevelsInput:
			output, err := analyticsStockLevels(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AnalyticsExplainChangeInput:
			output, err := analyticsExplainChange(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case AnalyticsAskYourBusinessInput:
			output, err := analyticsAskYourBusiness(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportStartConversationInput:
			output, err := supportStartConversation(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportPostMessageInput:
			output, err := supportPostMessage(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportListConversationsInput:
			output, err := supportListConversations(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportListTicketsInput:
			output, err := supportListTickets(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportLibraryInput:
			output, err := supportListLibrary(ctx, tx, claims.OrganizationID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportReadConversationInput:
			output, err := supportReadConversation(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportLookupOrderStatusInput:
			output, err := supportLookupOrderStatus(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportSearchKnowledgeInput:
			output, err := supportSearchKnowledge(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportEscalateConversationInput:
			output, err := supportEscalateConversation(ctx, tx, claims, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportStatusInput:
			output, err := supportResolveOrReopen(ctx, tx, claims, parsed, capabilityID)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportCreateTicketInput:
			output, err := supportCreateTicket(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportUpdateTicketInput:
			output, err := supportUpdateTicket(ctx, tx, claims.OrganizationID, parsed, now)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportSuggestCategoryInput:
			output, err := supportSuggestCategory(ctx, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportCreateCannedResponseInput:
			output, err := supportCreateCannedResponse(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		case SupportCreateKbArticleInput:
			output, err := supportCreateKbArticle(ctx, tx, claims.OrganizationID, parsed)
			if err != nil {
				return Result{}, err
			}
			data, err = marshalJS(output)
		default:
			return Result{}, errors.New("unsupported capability input")
		}
		if err != nil {
			return Result{}, err
		}
		var auditInput any = input
		if spec.risk == "secret" {
			auditInput = "[REDACTED: secret-class]"
		} else if parsed, ok := input.(SCIMProvisionUserInput); ok {
			if parsed.Email != "" {
				var provisioned SCIMProvisionUserOutput
				if err := json.Unmarshal(data, &provisioned); err != nil {
					return Result{}, err
				}
				auditInput = map[string]any{"operation": parsed.Operation, "userId": provisioned.ID}
			} else {
				auditInput = map[string]any{"operation": parsed.Operation, "userId": parsed.UserID}
			}
		} else if parsed, ok := input.(SCIMTokenCreateInput); ok {
			auditInput = map[string]any{"label": parsed.Label, "expiresInDays": parsed.ExpiresInDays}
		} else if parsed, ok := input.(SCIMTokenRevokeInput); ok {
			auditInput = map[string]any{"tokenId": parsed.TokenID}
		}
		auditPayload := map[string]any{"input": auditInput}
		if committedParseFailure != nil {
			auditPayload["status"] = "failed"
			auditPayload["error"] = committedParseFailure.message
		}
		payload, err := marshalJS(auditPayload)
		if err != nil {
			return Result{}, err
		}
		actorID := claims.ActorID
		capID := capabilityID
		var agentSessionID *string
		if claims.AgentSessionID != "" {
			agentSessionID = &claims.AgentSessionID
		}
		if _, _, err := ledger.AppendTx(ctx, tx, ledger.AppendEvent{
			OrgID:        claims.OrganizationID,
			ActorType:    claims.ActorType,
			ActorID:      actorID,
			Kind:         "capability.executed",
			CapabilityID: &capID,
			SessionID:    agentSessionID,
			Payload:      payload,
			OccurredAt:   now,
		}); err != nil {
			return Result{}, err
		}
		result := Result{OK: true, Data: data, receiptInverseData: receiptInverseData}
		if committedParseFailure != nil {
			result.OK = false
			result.Error = committedParseFailure.message
		}
		if intentKey != "" {
			if !automaticSCIMIntent || scimAutomaticReceiptCacheable(input, data) {
				if err := insertReceipt(ctx, tx, claims.OrganizationID, intentKey, capabilityID, inputHash, result); err != nil {
					return Result{}, err
				}
			}
		}
		if finalize != nil {
			if err := finalize(ctx, tx); err != nil {
				return Result{}, err
			}
		}
		return result, nil
	})
	if executionErr != nil {
		var request *documentsOCRRequest
		if errors.As(executionErr, &request) {
			parser := e.documentsOCR
			if parser == nil {
				return Result{}, errors.New("document OCR request has no configured parser")
			}
			markdown, parseErr := parser.ParseDocumentImage(ctx, request.mimeType, request.image)
			preparedCtx := withDocumentsOCRPrepared(ctx, documentsOCRPrepared{
				source:   request.source,
				markdown: markdown,
				err:      parseErr,
			})
			return e.executeWithFinalizer(preparedCtx, claims, capabilityID, rawInput, system, approvedApprovalID, finalize, lease, externalSCIM)
		}
	}
	return result, executionErr
}

func canonicalInputHash(input any) (string, error) {
	switch parsed := input.(type) {
	case MessagingDeleteMessageInput:
		canonical := map[string]any{"messageId": parsed.MessageID}
		if parsed.ExpectedDeletedAtProvided {
			canonical["expectedDeletedAt"] = parsed.ExpectedDeletedAt
		}
		return canonicalHash(canonical)
	case CreateCustomerInput:
		return CanonicalInputHash(parsed)
	case SaveCustomerViewInput, RestoreCustomerViewInput:
		return canonicalHash(parsed)
	case DeactivateCustomerInput:
		return CanonicalDeactivateCustomerInputHash(parsed)
	case SCIMProvisionUserInput:
		return canonicalHash(parsed)
	case SCIMTokenCreateInput, SCIMTokenRevokeInput:
		return canonicalHash(parsed)
	case CustomerMergeInput:
		return parsed.CanonicalHash()
	case CustomerMergeSnapshotInput:
		return parsed.CanonicalHash()
	case CustomerImportInput:
		return parsed.CanonicalHash()
	case CustomerUndoImportInput:
		return parsed.CanonicalHash()
	case CustomerRestoreImportInput:
		return parsed.CanonicalHash()
	case CustomerProfileUpdateInput:
		return parsed.CanonicalHash()
	case CustomerProfileSnapshotsInput:
		return parsed.CanonicalHash()
	case CreatorSubmitProposalInput, CreatorListProposalsInput, CreatorReviewProposalInput, CreatorListCapabilityGapsInput,
		CreatorScaffoldInput,
		CreatorVerifyPluginInput, CreatorPublishListingInput, CreatorRetractListingInput,
		CreatorInstallListingInput, CreatorListMarketplaceInput, CreatorStageCandidateInput,
		CreatorPromoteCandidateInput, CreatorRollbackCandidateInput, CreatorRecordCanaryOutcomeInput:
		return canonicalHash(parsed)
	case ListCustomersInput, GetCRMCustomerProfileInput, ListCRMCustomerCollectionInput, ListCustomerViewsInput, ListDealsInput, PipelineReportInput, ListTasksInput, CustomerTimelineInput,
		ListAuthoredDocsInput, IngestedDocumentsInput, ListDocumentVersionsInput, DocumentVersionIDInput,
		CreateDealInput, MoveDealStageInput, ConvertLeadInput, UndoLeadConversionInput, ReapplyLeadConversionInput,
		CreateTaskInput, CompleteTaskInput, UpdateTaskDetailsInput,
		CreateQuoteInput, AcceptQuoteInput, DeclineQuoteInput, ExpireQuoteInput, ListQuotesInput,
		CreateRecurringTemplateInput, PauseRecurringTemplateInput, ResumeRecurringTemplateInput, ListRecurringTemplatesInput,
		HRHireEmployeeInput, HRDeactivateEmployeeInput, HRListEmployeesInput, HRReportInput, HRUpdateEmployeeStructureInput,
		SalesCreateOrderInput, SalesCreateOrderFromQuoteInput, SalesUpdateDraftOrderInput, SalesConfirmOrderInput, SalesDeliverOrderInput, SalesCancelOrderInput, SalesListOrdersInput,
		CreateInvoiceInput, RecordFxRateInput, RecordPaymentInput, ReversePaymentInput, TrialBalanceInput,
		SubmitExpenseClaimInput, DecideExpenseClaimInput, PayExpenseClaimInput, ListExpenseClaimsInput, ListExpensePoliciesInput, SetExpensePolicyInput,
		CreateVendorInput, CreatePurchaseOrderInput, ReceiveGoodsInput, ReturnGoodsInput, CreateBillInput, PayBillInput, ReverseVendorPaymentInput,
		InventoryAdjustStockInput, InventoryCreateTransferInput, InventoryConfirmTransferInput, InventoryCancelTransferInput,
		InventoryReverseTransferInput, InventoryListTransfersInput,
		InventoryCreateCycleCountInput, InventoryRecordCycleCountsInput, InventoryPostCycleCountInput, InventoryCancelCycleCountInput,
		PosOpenSessionInput, PosCompleteSaleInput, PosCloseSessionInput, PosReturnSaleInput, PosShiftSummaryInput, PosListSessionsInput,
		CreditNoteInput, ShareInvoiceInput, GenerateDueInvoicesInput, ReverseEntryInput,
		AddBankAccountInput, ImportBankFeedInput, DeleteBankTransactionInput, MatchBankTransactionInput,
		UnmatchBankTransactionInput, BankReconciliationInput, ExcludeBankTransactionInput,
		UnexcludeBankTransactionInput, BankSummaryInput, ListBankingWorkspaceInput,
		CreatePurchaseRequestInput, DecidePurchaseRequestInput, CreateRfqInput, RecordQuoteInput,
		SelectWinningQuoteInput, ListPurchaseWorkflowInput,
		InventoryCreateItemInput, InventoryItemPatchInput, InventoryArchiveItemInput, InventoryCreateLocationInput,
		InventoryListLocationsInput, InventoryListLocationRecordsInput, InventoryListItemMetadataInput, InventoryLookupByBarcodeInput, InventoryListCycleCountsInput,
		InventoryImportItemsInput, InventoryUndoItemImportInput, InventoryRestoreItemImportInput,
		InventoryReserveStockInput, InventoryReleaseReservationInput, InventoryListReservationsInput,
		CreatePaymentRunInput, PaymentRunIDInput, ReversePaymentRunInput, ListPaymentRunsInput, ListPaymentRunBillsInput, APAgingInput,
		ClosePeriodInput, PeriodCloseCheckInput, CloseYearInput,
		SaveBudgetScenarioInput, BudgetScenarioVersionInput, ListBudgetScenariosInput, BudgetActualVsPlanInput,
		CreateTaxProfileInput, RemoveTaxProfileInput, CreateTaxCodeInput, ArchiveTaxCodeInput, ActivateTaxCodeInput, ListTaxCodesInput,
		CreateTaxReturnInput, TaxReturnIDInput, RecordTaxReturnSubmissionInput, RecordTaxReturnAcknowledgmentInput,
		HRRequestLeaveInput, HRCancelLeaveInput, HRDecideLeaveInput, HRLogTimeInput, HRDecideTimeEntryInput,
		HRClockInInput, HRClockOutInput, HRLeaveBalanceInput, HRLeaveCalendarInput, HRTimeReportInput, HRPendingTimeEntriesInput,
		HRCreatePayrollRunInput, HRExecutePayrollRunInput, HRVoidPayrollRunInput, HRReversePayrollPostingInput,
		HRAddApplicantInput, HRMoveApplicantInput, HRHireApplicantInput, HRListApplicantsInput,
		BillCreditNoteInput, ClosePurchaseOrderInput, ListReceiptsInput,
		InventoryPostValuationSummaryInput, InventoryReverseValuationSummaryInput, InventoryStockReportInput,
		InventoryReplenishmentPlanInput, InventoryItemHistoryInput, InventoryListLotsInput, InventoryRebuildStockProjectionsInput,
		ReportCurrencyMetadataInput, IncomeStatementInput, BalanceSheetInput, ListInvoicesInput, ArAgingInput, AccountingOverviewInput, CashBasisReportInput,
		CustomerStatementInput, SalesTaxReportInput, CashFlowInput, CashForecastInput,
		UnrealizedFxExposureInput, ReversePeriodFxRevaluationInput,
		BuildRemindersInput,
		ManufacturingCreateWorkOrderInput, ManufacturingWorkOrderIDInput, ManufacturingCompleteWorkOrderInput,
		ManufacturingRunRefInput, ManufacturingCheckProductionFeasibilityInput, ManufacturingWorkOrdersListInput,
		ManufacturingProduceFromBomInput,
		ManufacturingDefineBomInput, ManufacturingDeleteBomInput, ManufacturingRestoreBomInput, ManufacturingBomTreeInput, ManufacturingBomReportInput,
		ManufacturingCostPreviewInput, ManufacturingLotTraceInput, ManufacturingProductionRunsInput, ManufacturingOverviewReportInput,
		MarketingCreateSegmentInput, MarketingCreateCampaignInput, MarketingSendCampaignInput, MarketingCampaignAnalyticsInput, MarketingOverviewSnapshotInput,
		CreateProjectInput, ProjectBoardInput, ProjectCollectionInput, ArchiveProjectInput, RestoreProjectInput,
		CreateProjectTaskInput, DeleteProjectTaskInput, RestoreProjectTaskInput,
		MoveProjectTaskInput, RestoreProjectTaskPlacementInput,
		AssignProjectTaskInput, RestoreProjectTaskAssigneeInput,
		HRCreateOpeningInput, HRCloseOpeningInput,
		IAMModulesInput, IAMSetModuleConfigInput, IAMGetOrgPolicyInput, IAMSetOrgPolicyInput, IAMSetOrgBrandingInput, IAMSetAgentSoulInput,
		PurchasingListWorkspaceInput, PurchasingListVendorsInput, PurchasingGetPurchaseOrderInput, PurchasingSupplierPerformanceInput, PurchasingPriceHistoryInput, PurchasingSupplierStatementInput,
		SignalsListInput, SkillsFindInput, SkillsLoadInput,
		RoutinesCreateInput, RoutinesListInput, RoutinesUpdateInput, RoutinesDeleteInput, RoutinesRunNowInput,
		AnalyticsRenderReportInput, AnalyticsPipelineByStageInput, AnalyticsRevenueByMonthInput,
		AnalyticsInvoiceAgingInput, AnalyticsSalesByCustomerInput, AnalyticsStockLevelsInput,
		AnalyticsExplainChangeInput, AnalyticsAskYourBusinessInput,
		SupportStartConversationInput, SupportPostMessageInput, SupportListConversationsInput, SupportListTicketsInput, SupportLibraryInput,
		SupportReadConversationInput, SupportLookupOrderStatusInput, SupportSearchKnowledgeInput,
		SupportEscalateConversationInput, SupportStatusInput, SupportCreateTicketInput,
		SupportUpdateTicketInput, SupportSuggestCategoryInput, SupportCreateCannedResponseInput,
		SupportCreateKbArticleInput, SupportUpdateChannelSettingsInput, SupportRestoreChannelSettingsInput,
		IAMListMembersInput, IAMCreateRoleInput, IAMUpdateRolePermissionsInput, IAMAssignRoleInput, IAMInviteMemberInput,
		IAMCreateSSOConnectionInput, IAMSSOConnectionIDInput,
		SettingsConfigureAiProviderInput, SettingsRestoreAiProviderInput, HarnessApproveCompositionInput, HarnessListCompositionsInput,
		DocumentsInput,
		MessagingSendMessageInput, MessagingListConversationsInput, MessagingReadMessagesInput, MessagingSearchMessagesInput,
		notificationReceiptInput, notificationRestoreReceiptInput,
		MessagingListPeopleInput, MessagingCreateConversationInput, MessagingUpdateConversationInput,
		MessagingArchiveConversationInput, MessagingConversationIDInput, MessagingAddMemberInput,
		MessagingEditMessageInput, MessagingRestoreMessageEditInput, MessagingRestoreMessageDeleteInput, MessagingAdvanceReadCursorInput,
		MessagingRestoreReadCursorInput, MessagingMessageReactionInput, MessagingMessagePinInput,
		MessagingUpdateConversationPresenceInput, MessagingRestoreConversationPresenceInput,
		MessagingUploadMessageAttachmentInput, MessagingDeletePendingAttachmentInput:
		return canonicalHash(parsed)
	case UpsertOperationalRecordInput, GetOperationalRecordInput, ListOperationalRecordsInput:
		return canonicalHash(parsed)
	default:
		return "", errors.New("unsupported capability input")
	}
}

func verifySystemApproval(
	ctx context.Context,
	tx pgx.Tx,
	orgID, capabilityID, approvalID, inputHash string,
	now time.Time,
) (bool, error) {
	var storedCapabilityID, status string
	var storedPayload []byte
	var unexpired bool
	err := tx.QueryRow(ctx, `
		SELECT capability_id, status, payload,
	       expires_at IS NULL OR expires_at > $3::timestamptz
		FROM approvals
		WHERE id = $1::uuid AND org_id = $2::uuid`, approvalID, orgID, now).
		Scan(&storedCapabilityID, &status, &storedPayload, &unexpired)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if storedCapabilityID != capabilityID || !unexpired || status != "executing" {
		return false, nil
	}
	digest, err := InputHash(storedPayload)
	if err != nil {
		return false, nil
	}
	return digest == inputHash, nil
}

func verifyIdentity(ctx context.Context, tx pgx.Tx, claims authbridge.CapabilityClaims, now time.Time) error {
	if claims.AuthSessionID == "" {
		return ErrSessionInvalid
	}
	var authEmail string
	var expiresAt time.Time
	err := tx.QueryRow(ctx, `
		SELECT au.email, s.expires_at
		FROM auth_session s
		JOIN auth_user au ON au.id = s.user_id
		WHERE s.id = $1 AND au.email_verified = true AND s.expires_at > $2`, claims.AuthSessionID, now).Scan(&authEmail, &expiresAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrSessionInvalid
	}
	if err != nil {
		return err
	}
	if expiresAt.IsZero() || !expiresAt.After(now) {
		return ErrSessionInvalid
	}
	var member bool
	err = tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM memberships WHERE org_id = $1::uuid AND user_id = $2::uuid)`, claims.OrganizationID, claims.Subject).Scan(&member)
	if err != nil {
		return err
	}
	if !member {
		return ErrNotMember
	}
	var domainEmail string
	err = tx.QueryRow(ctx, `SELECT email FROM users WHERE id = $1::uuid`, claims.Subject).Scan(&domainEmail)
	if errors.Is(err, pgx.ErrNoRows) || normalizeIdentityEmail(authEmail) != normalizeIdentityEmail(domainEmail) {
		return ErrSessionInvalid
	}
	if err != nil {
		return err
	}
	if claims.ActorType == "agent" {
		if claims.AgentSessionID == "" || !isUUID(claims.AgentSessionID) {
			return ErrSessionInvalid
		}
		var agentSession bool
		err = tx.QueryRow(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM agent_sessions
				WHERE id = $1::uuid AND org_id = $2::uuid AND user_id = $3::uuid AND status = 'open'
			)`, claims.AgentSessionID, claims.OrganizationID, claims.Subject).Scan(&agentSession)
		if err != nil {
			return err
		}
		if !agentSession {
			return ErrSessionInvalid
		}
	} else if claims.AgentSessionID != "" {
		return ErrSessionInvalid
	}
	return nil
}

func normalizeIdentityEmail(value string) string {
	trimmed := strings.TrimFunc(value, func(r rune) bool { return unicode.IsSpace(r) || r == '\ufeff' })
	return cases.Lower(language.Und).String(trimmed)
}

func effectivePermissions(ctx context.Context, tx pgx.Tx, claims authbridge.CapabilityClaims) (map[string]bool, error) {
	rows, err := tx.Query(ctx, `
		SELECT DISTINCT rp.permission_key
		FROM user_roles ur
		JOIN role_permissions rp ON rp.role_id = ur.role_id AND rp.org_id = ur.org_id
		WHERE ur.org_id = $1::uuid AND ur.user_id = $2::uuid`, claims.OrganizationID, claims.Subject)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	grants := make(map[string]bool)
	for rows.Next() {
		var permission string
		if err := rows.Scan(&permission); err != nil {
			return nil, err
		}
		grants[permission] = true
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	effective := make(map[string]bool)
	for _, permission := range claims.Permissions {
		if permission == "*" && grants["*"] {
			effective["*"] = true
			continue
		}
		if permission == "*" {
			for grant := range grants {
				effective[grant] = true
			}
		} else if grants[permission] || grants["*"] {
			effective[permission] = true
		}
	}
	return effective, nil
}

// Settings is a platform surface, not an optional business module, and the
// spine modules below can never be switched off. Mirrors createDbModuleGate in
// apps/web/src/server/kernel.ts: without these a saved enabled_modules list
// silently disabled IAM governance in Go while TypeScript still allowed it.
var alwaysEnabledModuleIDs = map[string]bool{
	"settings":   true,
	"iam":        true,
	"signals":    true,
	"routines":   true,
	"operations": true,
}

func isModuleEnabled(ctx context.Context, tx pgx.Tx, orgID, moduleID string) (bool, error) {
	if alwaysEnabledModuleIDs[moduleID] {
		return true, nil
	}
	if orgID == "" {
		return true, nil
	}
	var enabledModules []byte
	err := tx.QueryRow(ctx, `SELECT enabled_modules FROM organizations WHERE id = $1::uuid`, orgID).Scan(&enabledModules)
	if err != nil {
		return false, err
	}
	if len(enabledModules) == 0 || string(enabledModules) == "null" {
		return true, nil
	}
	var modules []string
	if err := json.Unmarshal(enabledModules, &modules); err != nil {
		return false, nil
	}
	for _, enabled := range modules {
		if enabled == moduleID {
			return true, nil
		}
	}
	return false, nil
}

type policyRule struct {
	CapabilityPattern   string
	MaxRiskAutonomous   string
	MoneyThresholdMinor *int64
	RequiresApprovalFor []string
}

func requiresApproval(ctx context.Context, tx pgx.Tx, claims authbridge.CapabilityClaims, capabilityID string, spec capabilitySpec, input any) (bool, string, error) {
	if spec.approvalExempt {
		return false, "private reversible draft staging; final message send remains governed", nil
	}
	rows, err := tx.Query(ctx, `
		SELECT capability_pattern, max_risk_autonomous, money_threshold_minor, requires_approval_for
		FROM policies WHERE org_id = $1::uuid`, claims.OrganizationID)
	if err != nil {
		return false, "", err
	}
	defer rows.Close()
	var matching []policyRule
	for rows.Next() {
		var rule policyRule
		var requiresRaw []byte
		if err := rows.Scan(&rule.CapabilityPattern, &rule.MaxRiskAutonomous, &rule.MoneyThresholdMinor, &requiresRaw); err != nil {
			return false, "", err
		}
		if json.Unmarshal(requiresRaw, &rule.RequiresApprovalFor) != nil {
			rule.RequiresApprovalFor = nil
		}
		if matchesCapability(rule.CapabilityPattern, capabilityID) {
			matching = append(matching, rule)
		}
	}
	if err := rows.Err(); err != nil {
		return false, "", err
	}
	rows.Close()
	if claims.ActorType != "human" && claims.ActorType != "agent" && claims.ActorType != "system" {
		return false, "within policy", nil
	}
	humanStrict := false
	for _, rule := range matching {
		for _, risk := range rule.RequiresApprovalFor {
			if risk == "*" || risk == spec.risk {
				humanStrict = true
				break
			}
		}
		if humanStrict {
			break
		}
	}
	sort.Slice(matching, func(i, j int) bool {
		if len(matching[i].CapabilityPattern) != len(matching[j].CapabilityPattern) {
			return len(matching[i].CapabilityPattern) > len(matching[j].CapabilityPattern)
		}
		return riskRank(matching[i].MaxRiskAutonomous) < riskRank(matching[j].MaxRiskAutonomous)
	})
	maxRisk := "write"
	threshold := spec.moneyThresholdMinor
	if len(matching) > 0 {
		maxRisk = matching[0].MaxRiskAutonomous
		if matching[0].MoneyThresholdMinor != nil {
			threshold = *matching[0].MoneyThresholdMinor
		}
	}
	if claims.ActorType == "human" && humanStrict {
		if spec.risk == "money" {
			amount, known := moneyAmount(input)
			if !known || amount == nil {
				return true, "amount is not knowable before execution; human approval required", nil
			}
			if *amount > threshold {
				return true, fmt.Sprintf("amount %d exceeds autonomous threshold %d", *amount, threshold), nil
			}
		} else {
			return true, fmt.Sprintf("risk class %q requires human approval by organization policy", spec.risk), nil
		}
	}
	if (claims.ActorType == "agent" || claims.ActorType == "system") && (spec.risk == "identity" || spec.risk == "destructive") {
		return true, fmt.Sprintf("risk class %q always requires human authority", spec.risk), nil
	}
	if (claims.ActorType == "agent" || claims.ActorType == "system") && spec.risk == "money" {
		amount, known := moneyAmount(input)
		if !known || amount == nil {
			return true, "amount is not knowable before execution; human approval required", nil
		}
		if *amount > threshold {
			return true, fmt.Sprintf("amount %d exceeds autonomous threshold %d", *amount, threshold), nil
		}
		return false, "within policy", nil
	}
	if (claims.ActorType == "agent" || claims.ActorType == "system") && spec.risk != "money" && riskRank(spec.risk) > riskRank(maxRisk) {
		return true, fmt.Sprintf("org policy caps autonomy at %q", maxRisk), nil
	}
	return false, "within policy", nil
}

func moneyAmount(input any) (*int64, bool) {
	switch parsed := input.(type) {
	case RecordPaymentInput:
		return &parsed.AmountMinor, true
	case ReversePaymentInput:
		return nil, true
	case PayExpenseClaimInput:
		return &parsed.AmountMinor, true
	case PayBillInput:
		return &parsed.AmountMinor, true
	case ReverseVendorPaymentInput, PosReturnSaleInput:
		return nil, true
	case PosCompleteSaleInput:
		totals, err := posComputeSaleTotals(parsed.Lines)
		if err != nil {
			return nil, false
		}
		return &totals.totalMinor, true
	case HRExecutePayrollRunInput:
		return &parsed.ExpectedTotalNetMinor, true
	case CreatePurchaseOrderInput:
		return purchaseOrderCommitmentMinor(parsed)
	default:
		return nil, false
	}
}

func matchesCapability(pattern, capabilityID string) bool {
	if pattern == "*" || pattern == "*.*" {
		return true
	}
	if strings.HasSuffix(pattern, ".*") {
		return strings.HasPrefix(capabilityID, strings.TrimSuffix(pattern, "*"))
	}
	return pattern == capabilityID
}

func riskRank(risk string) int {
	switch risk {
	case "read":
		return 0
	case "write":
		return 1
	case "money":
		return 2
	case "identity":
		return 3
	case "destructive":
		return 4
	case "secret":
		return 5
	default:
		return 0
	}
}

func (e *Executor) requestApproval(ctx context.Context, tx pgx.Tx, claims authbridge.CapabilityClaims, capabilityID, risk string, input any, inputHash, rationale string, now time.Time) (string, error) {
	payload, err := marshalJS(input)
	if err != nil {
		return "", err
	}
	var agentSessionID *string
	if claims.AgentSessionID != "" {
		agentSessionID = &claims.AgentSessionID
	}
	var requestedByUserID any
	if claims.ActorType != "system" {
		requestedByUserID = claims.Subject
	}
	var approvalID string
	var intentID, inputDigest any
	if claims.IntentID != "" {
		intentID = claims.IntentID
		inputDigest = inputHash
	}
	version := 1
	var supersedesApprovalID any
	if requestedByUserID != nil && risk == "money" && (capabilityID == createPurchaseOrderCapabilityID || capabilityID == selectWinningQuoteCapabilityID) {
		if err := tx.QueryRow(ctx, `
			SELECT COALESCE(MAX(version), 0) + 1
			FROM approvals
			WHERE org_id = $1::uuid AND capability_id = $2 AND requested_by_user_id = $3::uuid`,
			claims.OrganizationID, capabilityID, requestedByUserID).Scan(&version); err != nil {
			return "", err
		}
		rows, err := tx.Query(ctx, `
			UPDATE approvals
			SET status = 'superseded', decided_at = $4, decision_comment = 'Superseded by a newer proposal version'
			WHERE org_id = $1::uuid AND capability_id = $2 AND requested_by_user_id = $3::uuid AND status = 'pending'
			RETURNING id::text`,
			claims.OrganizationID, capabilityID, requestedByUserID, now)
		if err != nil {
			return "", err
		}
		for rows.Next() {
			var supersededID string
			if err := rows.Scan(&supersededID); err != nil {
				rows.Close()
				return "", err
			}
			if supersedesApprovalID == nil {
				supersedesApprovalID = supersededID
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return "", err
		}
		rows.Close()
	}
	if err := tx.QueryRow(ctx, `
		INSERT INTO approvals (org_id, session_id, requested_by_user_id, capability_id, risk_class, payload, rationale, status, expires_at, intent_id, input_hash, version, supersedes_approval_id)
		VALUES ($1::uuid, $2::uuid, $3::uuid, $4, $5, $6::jsonb, $7, 'pending', $8, $9, $10, $11, $12)
		RETURNING id::text`, claims.OrganizationID, agentSessionID, requestedByUserID, capabilityID, risk, payload, rationale, now.Add(approvalTTL), intentID, inputDigest, version, supersedesApprovalID).Scan(&approvalID); err != nil {
		return "", err
	}
	request := struct {
		CapabilityID         string `json:"capabilityId"`
		RiskClass            string `json:"riskClass"`
		Payload              any    `json:"payload"`
		Rationale            string `json:"rationale"`
		Version              int    `json:"version"`
		SupersedesApprovalID any    `json:"supersedesApprovalId,omitempty"`
	}{CapabilityID: capabilityID, RiskClass: risk, Payload: input, Rationale: rationale, Version: version, SupersedesApprovalID: supersedesApprovalID}
	requestJSON, err := marshalJS(request)
	if err != nil {
		return "", err
	}
	actorID := claims.ActorID
	capID := capabilityID
	if err := e.enqueueApprovalNotifications(ctx, tx, claims.OrganizationID, request); err != nil {
		return "", err
	}
	if err := bestEffortApprovalFeed(ctx, tx, claims.OrganizationID, approvalID, capabilityID, rationale); err != nil {
		return "", err
	}
	if _, _, err := ledger.AppendTx(ctx, tx, ledger.AppendEvent{
		OrgID:        claims.OrganizationID,
		ActorType:    claims.ActorType,
		ActorID:      actorID,
		Kind:         "approval.requested",
		CapabilityID: &capID,
		SessionID:    agentSessionID,
		Payload:      requestJSON,
		OccurredAt:   now,
	}); err != nil {
		return "", err
	}
	return approvalID, nil
}

func (e *Executor) enqueueApprovalNotifications(ctx context.Context, tx pgx.Tx, orgID string, request any) error {
	if e.webhookURL != "" {
		var body struct {
			Event        string `json:"event"`
			CapabilityID string `json:"capabilityId"`
			Risk         string `json:"risk"`
			Rationale    string `json:"rationale"`
		}
		encoded, err := json.Marshal(request)
		if err != nil {
			return err
		}
		var requestMap map[string]json.RawMessage
		if err := json.Unmarshal(encoded, &requestMap); err != nil {
			return err
		}
		if err := json.Unmarshal(requestMap["capabilityId"], &body.CapabilityID); err != nil {
			return err
		}
		if err := json.Unmarshal(requestMap["riskClass"], &body.Risk); err != nil {
			return err
		}
		if err := json.Unmarshal(requestMap["rationale"], &body.Rationale); err != nil {
			return err
		}
		body.Event = "approval.requested"
		if err := e.insertOutbox(ctx, tx, orgID, "webhook", "approval.webhook", map[string]any{"req": request, "orgId": orgID}, map[string]any{"url": e.webhookURL, "body": body}); err != nil {
			return err
		}
	}
	if e.smtpHost != "" && e.smtpTo != "" {
		var requestMap map[string]json.RawMessage
		encoded, err := json.Marshal(request)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(encoded, &requestMap); err != nil {
			return err
		}
		var capabilityID, risk, rationale string
		if err := json.Unmarshal(requestMap["capabilityId"], &capabilityID); err != nil {
			return err
		}
		if err := json.Unmarshal(requestMap["riskClass"], &risk); err != nil {
			return err
		}
		if err := json.Unmarshal(requestMap["rationale"], &rationale); err != nil {
			return err
		}
		text := "An action is waiting for human approval.\n\nCapability: " + capabilityID + "\nRisk class: " + risk + "\nRationale: " + rationale + "\n\nOpen the Approvals inbox to decide."
		payload := map[string]any{"to": e.smtpTo, "subject": "[Chaste] Approval needed: " + capabilityID, "text": text}
		if err := e.insertOutbox(ctx, tx, orgID, "email", "approval.email", map[string]any{"req": request, "orgId": orgID}, payload); err != nil {
			return err
		}
	}
	return nil
}

func (e *Executor) insertOutbox(ctx context.Context, tx pgx.Tx, orgID, kind, keyKind string, keyValue, payload any) error {
	keyRaw, err := marshalJS(keyValue)
	if err != nil {
		return err
	}
	keyObject, err := decodeJSON(keyRaw)
	if err != nil {
		return err
	}
	keyBytes, err := marshalJS(keyObject)
	if err != nil {
		return err
	}
	keyHash := sha256.Sum256(keyBytes)
	dedupeKey := "notification:" + keyKind + ":" + hex.EncodeToString(keyHash[:])
	payloadJSON, err := marshalJS(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO outbox_messages (org_id, kind, dedupe_key, provider_operation_id, payload)
		VALUES ($1::uuid, $2, $3, gen_random_uuid(), $4::jsonb)
		ON CONFLICT (org_id, dedupe_key) DO NOTHING`, orgID, kind, dedupeKey, payloadJSON)
	return err
}

func bestEffortApprovalFeed(ctx context.Context, tx pgx.Tx, orgID, approvalID, capabilityID, rationale string) error {
	if _, err := tx.Exec(ctx, `SAVEPOINT approval_feed`); err != nil {
		return err
	}
	title := (capabilityID + " needs approval - " + rationale)
	if len(title) > 200 {
		title = title[:200]
	}
	_, insertErr := tx.Exec(ctx, `
		INSERT INTO notifications (org_id, user_id, kind, title, body, href)
		VALUES ($1::uuid, NULL, 'approval.requested', $2, $3, '/approvals')`, orgID, title, approvalID)
	if insertErr != nil {
		if _, err := tx.Exec(ctx, `ROLLBACK TO SAVEPOINT approval_feed`); err != nil {
			return err
		}
	}
	_, err := tx.Exec(ctx, `RELEASE SAVEPOINT approval_feed`)
	return err
}

type actionReceipt struct {
	CapabilityID string
	InputHash    string
	OK           bool
	Data         json.RawMessage
	InverseData  json.RawMessage
	Error        string
	Outcome      string
	Replayed     bool
}

func loadReceipt(ctx context.Context, tx pgx.Tx, orgID, intentKey string) (actionReceipt, bool, error) {
	var receipt actionReceipt
	var data []byte
	err := tx.QueryRow(ctx, `
		SELECT capability_id, input_hash, ok, data, COALESCE(error, ''), outcome
		FROM action_receipts WHERE org_id = $1::uuid AND intent_key = $2`, orgID, intentKey).
		Scan(&receipt.CapabilityID, &receipt.InputHash, &receipt.OK, &data, &receipt.Error, &receipt.Outcome)
	if errors.Is(err, pgx.ErrNoRows) {
		return actionReceipt{}, false, nil
	}
	if err != nil {
		return actionReceipt{}, false, err
	}
	receipt.Data = append(json.RawMessage(nil), data...)
	if receipt.CapabilityID == convertLeadCapabilityID || receipt.CapabilityID == undoLeadConversionCapabilityID {
		var stored struct {
			Version int             `json:"version"`
			Result  json.RawMessage `json:"result"`
			Inverse json.RawMessage `json:"inverse"`
		}
		if json.Unmarshal(data, &stored) == nil && stored.Version == 1 && len(stored.Result) > 0 {
			receipt.Data = append(json.RawMessage(nil), stored.Result...)
			receipt.InverseData = append(json.RawMessage(nil), stored.Inverse...)
		}
	}
	return receipt, true, nil
}

func loadApprovalByIntent(ctx context.Context, tx pgx.Tx, orgID, intentID string) (approvalRecord, bool, error) {
	var approval approvalRecord
	err := tx.QueryRow(ctx, `
		SELECT id::text, org_id::text, capability_id, status, COALESCE(rationale, ''), input_hash
		FROM approvals WHERE org_id = $1::uuid AND intent_id = $2`, orgID, intentID).
		Scan(&approval.ID, &approval.OrgID, &approval.CapabilityID, &approval.Status, &approval.Rationale, &approval.InputHash)
	if errors.Is(err, pgx.ErrNoRows) {
		return approvalRecord{}, false, nil
	}
	if err != nil {
		return approvalRecord{}, false, err
	}
	return approval, true, nil
}

func insertReceipt(ctx context.Context, tx pgx.Tx, orgID, intentKey, capabilityID, inputHash string, result Result) error {
	data := result.Data
	if (capabilityID == convertLeadCapabilityID || capabilityID == undoLeadConversionCapabilityID) && len(result.receiptInverseData) > 0 {
		stored, err := marshalJS(struct {
			Version int             `json:"version"`
			Result  json.RawMessage `json:"result"`
			Inverse json.RawMessage `json:"inverse"`
		}{Version: 1, Result: result.Data, Inverse: result.receiptInverseData})
		if err != nil {
			return err
		}
		data = stored
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO action_receipts (org_id, intent_key, capability_id, input_hash, ok, outcome, data, error)
		VALUES ($1::uuid, $2, $3, $4, $5, 'known', $6::jsonb, NULLIF($7, ''))`,
		orgID, intentKey, capabilityID, inputHash, result.OK, data, result.Error)
	return err
}

func createCustomer(ctx context.Context, tx pgx.Tx, claims authbridge.CapabilityClaims, input CreateCustomerInput) (CreateCustomerOutput, error) {
	rows, err := tx.Query(ctx, `
		SELECT name, email, phone FROM customers
		WHERE org_id = $1::uuid AND merged_into_customer_id IS NULL
		LIMIT 500`, claims.OrganizationID)
	if err != nil {
		return CreateCustomerOutput{}, err
	}
	existing := make([]crm.CustomerFingerprint, 0, 500)
	for rows.Next() {
		var fingerprint crm.CustomerFingerprint
		if err := rows.Scan(&fingerprint.Name, &fingerprint.Email, &fingerprint.Phone); err != nil {
			rows.Close()
			return CreateCustomerOutput{}, err
		}
		existing = append(existing, fingerprint)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return CreateCustomerOutput{}, err
	}
	rows.Close()
	verdict := crm.FindDuplicate(existing, crm.CustomerFingerprint{Name: input.Name, Email: input.Email, Phone: input.Phone})
	var updatedByUserID *string
	if claims.ActorType == "human" {
		updatedByUserID = claims.ActorID
	}
	var customerID string
	err = tx.QueryRow(ctx, `
		INSERT INTO customers (org_id, name, email, phone, preferred_contact_method, do_not_contact, updated_by_user_id)
		VALUES ($1::uuid, $2, $3, $4, $5, $6, $7::uuid)
		RETURNING id::text`, claims.OrganizationID, input.Name, input.Email, input.Phone, input.PreferredContactMethod, input.DoNotContact, updatedByUserID).Scan(&customerID)
	if err != nil {
		return CreateCustomerOutput{}, err
	}
	var warning *string
	if verdict.Duplicate && verdict.ExistingName != nil && verdict.Reason != nil {
		value := `Looks like existing customer "` + *verdict.ExistingName + `" (matched by ` + string(*verdict.Reason) + `). Merge or deactivate one of them.`
		warning = &value
	}
	return CreateCustomerOutput{CustomerID: customerID, DuplicateWarning: warning}, nil
}

func deactivateCustomer(ctx context.Context, tx pgx.Tx, orgID string, input DeactivateCustomerInput, now time.Time) (DeactivateCustomerOutput, error) {
	_, err := tx.Exec(ctx, `
		UPDATE customers SET deactivated_at = $1
		WHERE org_id = $2::uuid AND id = $3::uuid`, now, orgID, input.CustomerID)
	if err != nil {
		return DeactivateCustomerOutput{}, err
	}
	return DeactivateCustomerOutput{Deactivated: true}, nil
}
