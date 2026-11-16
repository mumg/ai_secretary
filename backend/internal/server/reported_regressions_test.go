//go:build regression

package server

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// This suite is local-only. It is deliberately excluded from the default Go
// test build (and GitHub Actions) but runs from scripts/precommit.sh.
func TestReportedProcessingRegressions(t *testing.T) {
	directory := filepath.Join("..", "..", "..", "regression", "cases")
	files, err := filepath.Glob(filepath.Join(directory, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("reported regression cases unavailable: %v", err)
	}
	for _, path := range files {
		path := path
		t.Run(filepath.Base(path), func(t *testing.T) {
			var tc struct {
				Kind             string `json:"kind"`
				ID               string `json:"id"`
				Status           string `json:"status"`
				ReportedBehavior string `json:"reported_behavior"`
				ExpectedBehavior string `json:"expected_behavior"`
				Event            struct {
					Direction    string `json:"direction"`
					Body         string `json:"body"`
					Participants []M    `json:"participants"`
				} `json:"event"`
				PreviousEvent struct {
					Direction string `json:"direction"`
					Body      string `json:"body"`
				} `json:"previous_event"`
				UserIdentity struct {
					Names     []string `json:"names"`
					Addresses []string `json:"addresses"`
				} `json:"user_identity"`
				Candidate              M        `json:"candidate"`
				ExpectedTasks          *int     `json:"expected_tasks"`
				Assignment             string   `json:"assignment"`
				Assignee               M        `json:"assignee"`
				Mention                string   `json:"mention"`
				AmbiguousParticipant   M        `json:"ambiguous_participant"`
				CompletionReport       string   `json:"completion_report"`
				CompletionConfirmation string   `json:"completion_confirmation"`
				Subject                string   `json:"subject"`
				SearchQuery            string   `json:"search_query"`
				DaysAgo                int      `json:"days_ago"`
				SeriesUID              string   `json:"series_uid"`
				LocationURL            string   `json:"location_url"`
				BodyURL                string   `json:"body_url"`
				TranscriptURL          string   `json:"transcript_url"`
				DocumentPrefix         string   `json:"document_prefix"`
				DocumentTail           string   `json:"document_tail"`
				Repeat                 int      `json:"repeat"`
				ExpectedFact           string   `json:"expected_fact"`
				AllowedStatuses        []string `json:"allowed_statuses"`
				JiraIssue              M        `json:"jira_issue"`
				IncorrectDelegation    M        `json:"incorrect_delegation"`
				ExpectedNewDelegations *int     `json:"expected_new_delegations"`
				DirectAssignment       string   `json:"direct_assignment"`
			}
			content, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(content, &tc); err != nil {
				t.Fatal(err)
			}
			if tc.Status == "retired" {
				t.Skip("Retired: the reported failure belonged to the removed script executor; plan steps are now executed by the model")
			}
			if tc.Status == "pending" {
				t.Skip("Awaiting the documented live validation; this case is not counted as a passed regression")
			}
			if tc.Kind == "incoming_missing_deadline" {
				TestFocusedIncomingTaskKeepsAbsentDeadline(t)
				return
			}
			if tc.Kind == "mail_action_completion" {
				TestFocusedTaskCompletionUsesCurrentOutgoingEvidence(t)
				TestOutgoingTaskActionsConstrainCompletionReferences(t)
				return
			}
			if tc.Kind == "outgoing_self_commitment" {
				TestFocusedOutgoingCommitmentPersistsPersonalTask(t)
				return
			}
			if tc.Kind == "chat_context_direct_reading" {
				TestChatContextPreparationCoreContractsAlwaysKnown(t)
				TestChatContextPreparationReadersSurviveCatalogReduction(t)
				TestChatContextPreparationUsesScopedReadHandlers(t)
				return
			}
			if tc.Kind == "task_merge_explicit_primary" {
				TestTaskMergePreservesAllContextAndExplicitPrimary(t)
				return
			}
			if tc.Kind == "chat_context_skill_selection" {
				TestSkillContextMatchRequiresAllConditions(t)
				TestChatContextSkillActivationAndWithdrawal(t)
				return
			}
			if tc.Kind == "chat_skill_review_scope" {
				TestChatReviewsReceiveTheActiveMethod(t)
				return
			}
			if tc.Kind == "chat_merged_task_context" {
				TestChatResolvesMergedTaskContext(t)
				TestMergedChatRelatedContextKeepsSpaceScope(t)
				return
			}
			if tc.Kind == "context_links_conversations" || tc.Kind == "context_links_automatic_disabled" {
				TestContextSearchUsesWholeConversations(t)
				TestContextLinksManualCreationAndRemoval(t)
				return
			}
			if tc.Kind == "chat_drawio_guidance_input" {
				TestChatInvalidToolInputDoesNotRepeatAfterCatalogSearch(t)
				ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=Markdown skill guidance", "../../../plugins/drawio/engine.test.mjs")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("drawio guidance regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_tool_preparation_overhead" {
				TestDynamicChatNoProgressPausesAcrossRestart(t)
				TestChatContextSkillActivationAndWithdrawal(t)
				TestChatDiscoveryKeepsNamedPackageAndFileTools(t)
				TestChatDiscoveryRetainsSmallLoadedContractsBeyondEight(t)
				TestChatGoalReviewReusesOnlyUnchangedEvidence(t)
				TestToolSearchIndexesIncrementallyAndReusesContractVectors(t)
				return
			}
			if tc.Kind == "chat_program_research_only_final" {
				TestChatExecutionPipelineReplansInFinalResponseAfterRestart(t)
				TestChatFailedBatchKeepsStepCurrent(t)
				return
			}
			if tc.Kind == "chat_execution_plan_enrichment" {
				TestChatExecutionPlanEnrichmentAndOrdering(t)
				TestChatExecutionPipelineReplansInFinalResponseAfterRestart(t)
				TestChatExecutionPlanFailedCallKeepsPriorWrites(t)
				TestChatExecutionPlanFinalEnrichmentDoesNotConsumeRetries(t)
				TestChatExecutionPlanFinalWire(t)
				return
			}
			if tc.Kind == "chat_initial_goal_assessment" {
				TestChatInitialGoalAssessmentContract(t)
				TestChatInitialPlanGuardsBatch(t)
				TestChatInitialAssessmentEnrichesThenPlansAndExecutes(t)
				TestChatInitialAssessmentCanFinishWithoutPlan(t)
				return
			}
			if tc.Kind == "chat_openai_unsupported_unique_items" {
				TestOpenAIUniqueItemsIsValidatedLocally(t)
				TestOpenAIProgramEnvelopeTransport(t)
				TestEmptyProviderCompletionIsNotSchemaError(t)
				return
			}
			if tc.Kind == "chat_resolved_rejections_and_prompt_modules" {
				TestAcceptedDecisionResolvesEarlierRejections(t)
				TestChatPromptModulesMatchExactlyOneRule(t)
				TestChatPromptSendsOnlyRelevantScenarioRules(t)
				return
			}
			if tc.Kind == "chat_model_outage_and_context_priority" {
				TestChatModelWaitBacksOffOnlyForConsecutiveOutages(t)
				TestChatPlannerOutageKeepsTaskInsteadOfFailing(t)
				TestPlannerResponseRecoversWrappedJSONAndExplainsBrokenJSON(t)
				TestChatContextShortensRequestOnlyAfterOptionalTools(t)
				return
			}
			if tc.Kind == "chat_openai_single_system_message" {
				TestOpenAIProgramEnvelopeTransport(t)
				return
			}
			if tc.Kind == "chat_openai_root_schema" {
				TestOpenAIProgramSchemaEnvelope(t)
				TestOpenAIProgramEnvelopeTransport(t)
				return
			}
			if tc.Kind == "chat_program_display_step" {
				TestBatchDecisionWithoutDisplayStep(t)
				TestChatInitialPlanGuardsBatch(t)
				return
			}
			if tc.Kind == "chat_program_nested_jira_result" {
				TestJiraReadContractDescribesNestedIssue(t)
				return
			}
			if tc.Kind == "chat_program_file_inputs" {
				TestTemporaryFileDestinationIgnoresProjectHint(t)
				return
			}
			if tc.Kind == "chat_program_step_contracts" {
				TestProgramStepContractsOutrankUnrelatedSkillDependencies(t)
				TestProgramInitialMethodReaderSurvivesGenericMatches(t)
				TestProgramPreviewSelectionRetainsRequestedFormat(t)
				return
			}
			if tc.Kind == "chat_skill_style_guide_reading" {
				TestPresentationDeclaresMandatoryStyleReading(t)
				TestChatRequiredSkillResourcesLoadedBeforePlanning(t)
				return
			}
			if tc.Kind == "chat_reply_replans_before_resume" {
				TestChatUserInputReplansBeforeResumingBatch(t)
				TestChatFilesAndReviewAnswersRequireNewPlan(t)
				return
			}
			if tc.Kind == "chat_required_skill_resources" {
				TestChatRequiredSkillResourcesLoadedBeforePlanning(t)
				return
			}
			if tc.Kind == "jira_epic_reference" {
				cmd := exec.CommandContext(t.Context(), "node", "--test", "--test-name-pattern=epic reference normalizes", "../../../plugins/jira/management.test.mjs")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("epic reference: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_failed_task_continuation" {
				TestContinuationRestoresMethodBeforeWorkingArtifact(t)
				TestRepeatedContinuationRetainsOriginalSourceAndPlan(t)
				TestContinuationRespectsSelectionAndMethodLifecycle(t)
				TestContinuationProvidesSourceReadersWithoutDiscovery(t)
				TestContinuationMessageIdCannotMasqueradeAsArtifact(t)
				TestContinuationUsesInheritedMethodWithoutUserHints(t)
				return
			}
			if tc.Kind == "chat_program_autonomous_tool_repair" {
				TestChatSchemaDiagnosticSelectsActualBlockType(t)
				TestChatExecutionPlanFailedCallKeepsPriorWrites(t)
				return
			}
			if tc.Kind == "chat_program_invalid_response_recovery" {
				TestChatStepPlanningAcceptsPresentationFields(t)
				TestPlannerResponseRecoversWrappedJSONAndExplainsBrokenJSON(t)
				return
			}
			if tc.Kind == "chat_program_correction_output_limit" {
				TestLLMCorrectionsPreserveProviderOutputDefaults(t)
				return
			}
			if tc.Kind == "chat_policy_invented_tool_argument" {
				TestChatInternalSaveNeedsNoPermissionOrPolicyArgument(t)
				TestChatToolPermissionDefaults(t)
				TestChatPermissionsComeOnlyFromUserWords(t)
				TestChatPermissionProblemChecksTheChatContextFlag(t)
				TestChatGoalReviewContractListsEveryPermissionFlag(t)
				return
			}
			if tc.Kind == "chat_program_static_repair" {
				TestLLMRepeatedRenamedResourceCatalog(t)
				TestChatSkillPreparationAfterRejectedSkillCall(t)
				return
			}
			if tc.Kind == "chat_presentation_theme_content_and_stale_error" {
				TestChatReplanKeepsCompletedPrefix(t)
				TestChatResolvedRuntimeErrorsLeaveCurrentContext(t)
				TestChatContextPreservationRejectsLostContent(t)
				TestChatContextValidatesBeforeSaving(t)
				TestChatContextGuardedSaveIsAtomicAndScoped(t)
				return
			}
			if tc.Kind == "chat_program_false_achieved" {
				TestChatExecutionPipelineReplansInFinalResponseAfterRestart(t)
				TestChatFailedBatchKeepsStepCurrent(t)
				return
			}
			if tc.Kind == "chat_skill_preparation" {
				TestChatSkillPreparationWireAndBatchGuards(t)
				TestChatSkillPreparationBeforeCodeAndBetweenBatches(t)
				TestChatSkillPreparationRejectsWritesAndInvalidatesResources(t)
				TestChatSkillPreparationAfterRejectedSkillCall(t)
				return
			}
			if tc.Kind == "chat_skill_core_functions" {
				TestChatSkillPreparationCoreContractsAlwaysKnown(t)
				TestChatSkillPreparationAfterMistakenToolSearch(t)
				TestChatContextPreparationCoreContractsAlwaysKnown(t)
				TestChatContextPreparationReadersSurviveCatalogReduction(t)
				return
			}
			if tc.Kind == "chat_read_completion_loop" {
				TestChatExecutionSchemaPinsCurrentStep(t)
				TestChatReadOnlyPlanFinishesAfterRejectedBlockedAnswer(t)
				TestChatVerifiedGoalCanFinishAfterSuccessfulPreview(t)
				TestChatBatchFinishIsPlannedBeforeExecution(t)
				TestChatBatchReviewChecksOnlyListedAchievements(t)
				TestChatBatchContinuationPlansOnlyAfterResults(t)
				TestChatBatchSuccessDoesNotOfferForcedBlockedAnswer(t)
				TestChatBatchUpgradeReusesCompletedLegacyCall(t)
				TestChatBatchRestoresAssessmentWithoutInventingStepCompletion(t)
				TestChatBatchPartialAchievementStillRequiresRemainingWork(t)
				return
			}
			if tc.Kind == "chat_batch_empty_continuation" {
				TestChatBatchSchemaRejectsEmptyContinuationWithoutFreshResults(t)
				TestChatBatchEmptyContinuationConsumesNewResultsOnce(t)
				TestChatBatchContinuationPlansOnlyAfterResults(t)
				return
			}
			if tc.Kind == "chat_calendar_availability_reference" {
				TestChatCalendarRejectsContactIDBeforeDispatch(t)
				TestChatCalendarReferencesRequireFreshSnapshots(t)
				TestChatCalendarToolSchemaExposesPrerequisite(t)
				TestChatCalendarAvailabilityUsesToolsWithoutInvitations(t)
				TestDynamicChatToolTimezoneNeedsNoModelConversion(t)
				return
			}
			if tc.Kind == "address_book_shared_mailbox_ignore_list" {
				TestAddressBookSharedMailboxNamesAreNotPeople(t)
				TestAddressBookExcludedLocalContactsBeforeLimit(t)
				TestAddressBookExcludedExternalContactsAfterCache(t)
				return
			}
			if tc.Kind == "chat_presentation_inspection_bypassed" {
				TestChatInspectionRequiredBeforeRender(t)
				TestChatInspectionTracksRevisionAndResolvedData(t)
				TestChatInspectionRejectsNegativeAndForeignEvidence(t)
				TestChatBatchCannotDeferVerificationIndefinitely(t)
				TestChatBatchContinuationReachesRequiredCheckpoint(t)
				TestChatBatchCheckpointRequiresTheAcceptedExpectation(t)
				TestChatBatchVerifierSeesActualSavedNotes(t)
				TestChatScalarSavePointsToPatch(t)
				TestPluginInspectionContractIsValidated(t)
				TestOfficeInspectionDeclarationMatchesSchemas(t)
				ctx, cancel := context.WithTimeout(t.Context(), 40*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=inspection", "../../../plugins/office/presentation-preview.test.mjs")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("Office inspection regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_review_repetition_before_preview" {
				TestLLMReviewRepetitionRetriesOnlyOnce(t)
				TestLLMRepetitiveStreamStopsBeforeSuccess(t)
				return
			}
			if tc.Kind == "chat_context_save_validation_target" {
				TestChatContextSaveGenerationDistinguishesDataAndToolArguments(t)
				TestChatContextSaveTargetSchemaPreservesPartialUpdates(t)
				TestChatContextSaveTargetSchemaRejectsReferenceValues(t)
				TestChatContextSaveRejectsSelfValidationBeforeWriting(t)
				TestChatContextSaveValidatesMergedPartialRecord(t)
				TestChatContextValidatesBeforeSaving(t)
				return
			}
			if tc.Kind == "llm_compatible_drawio_grammar" {
				TestLLMCompatibleGrammarPreventsDrawioCycle(t)
				TestCompatibleGrammarDoesNotRewriteLiteralPayloads(t)
				TestGrammarFileHeaderDoesNotCloseTheDocumentBodyEarly(t)
				return
			}
			if tc.Kind == "llm_single_response_long_cycle" {
				TestLLMLongSingleResponseCycle(t)
				TestLLMRepetitionPreservesLargeDistinctRows(t)
				TestLLMJSONStreamPreservesNestedStringsAndWhitespace(t)
				TestLLMSingleDecisionStreamRejectsSimulatedConversation(t)
				TestLLMDecisionStreamKeepsLegacyWrappedJSON(t)
				TestLLMVerificationDisablesThinking(t)
				return
			}
			if tc.Kind == "chat_step_generation_repetition" {
				TestStepRepetitionRecoversOnceWithoutExecutingActions(t)
				TestRecoveryTemplateControlExcludesHostedOpenAI(t)
				return
			}
			if tc.Kind == "chat_plugin_input_resource_typo" {
				TestUnavailablePluginInputNamesPathAndOnlyCurrentSkillCandidate(t)
				TestSkillResourcesThroughToolsAndLeases(t)
				return
			}
			if tc.Kind == "chat_model_short_references" {
				TestChatModelReferencesRoundTripScopeAndStaticLinks(t)
				TestChatModelReferencesCrossActualLLMBoundary(t)
				return
			}
			if tc.Kind == "chat_plugin_patch_missing_revision" {
				TestChatInspectionPatchReturnsActualContextRevision(t)
				TestChatInspectionNegativeResultStillReturnsCommittedRevision(t)
				TestChatContextPatchAndPluginShareCommittedVersion(t)
				return
			}
			if tc.Kind == "chat_context_index_reuse" {
				TestChatBatchVerifiedResultCanReuseContextIndex(t)
				return
			}
			if tc.Kind == "chat_discovered_contract_dropped" {
				TestChatDiscoveryKeepsSearchedToolCallableBehindLargeSchemas(t)
				TestProgramStepContractsOutrankUnrelatedSkillDependencies(t)
				TestChatDiscoveryKeepsSiblingContextContracts(t)
				return
			}
			if tc.Kind == "chat_required_skill_preparation" {
				TestSkillSearchMatchesInflectionsWithoutStopWordNoise(t)
				TestApplicableSkillRoutesTextTaskBeforeConversationAnswer(t)
				TestApplicableSkillIsLoadedAndCannotBeSkippedAtCompletion(t)
				TestLLMSkillSelectionRepetitionRetriesOnlyOnce(t)
				return
			}
			if tc.Kind == "chat_inspection_normalization" {
				TestInspectionAutomaticPatchIsSavedAndAuthorizesItsActualRevision(t)
				TestInspectionConcurrentNormalizationDoesNotOverwriteEdits(t)
				TestLargeInspectionKeepsActualRevisionAndControlFacts(t)
				TestCompletionReviewReceivesCurrentSavedBodies(t)
				return
			}
			if tc.Kind == "chat_undeclared_inspection" {
				TestUndeclaredInspectionIsNotInventedForPlugin(t)
				TestChatDiscoveryDoesNotPromoteAnotherDocumentFamily(t)
				TestToolArgumentsIdentifyOnlyUniqueDeclaredSibling(t)
				return
			}
			if tc.Kind == "chat_source_reference_wrong_identifier" {
				TestChatContextSourceIDsAreNotFileOrRunIDs(t)
				TestChatContextSourceReferencesRemainScoped(t)
				return
			}
			if tc.Kind == "chat_tool_argument_pairing" {
				TestChatBatchSchemaPairsToolWithItsArguments(t)
				TestChatToolArgumentBoundaryRemainsASuperset(t)
				TestChatToolBoundaryDescribesArrayItems(t)
				TestChatToolBoundaryAvoidsPatternLengthGrammarConflict(t)
				TestChatToolBoundaryPreservesPatternSearchSemantics(t)
				return
			}
			if tc.Kind == "chat_tool_scalar_union" {
				TestChatDrawioPreviewGenerationPreservesPageUnion(t)
				TestChatToolFieldUnionsStayShallowAndGrammarCompatible(t)
				return
			}
			if tc.Kind == "chat_batch_grammar_alternatives" {
				TestChatToolBoundaryExpandsRequiredOnlyAlternatives(t)
				TestChatToolBoundaryMergesSingleRequiredFragment(t)
				TestChatToolBoundaryKeepsTypedAlternatives(t)
				TestChatBatchSchemaPairsToolWithItsArguments(t)
				return
			}
			if tc.Kind == "chat_openai_strict_schema" {
				TestOpenAIStrictSchemaClosesObjectsAndEncodesFreeForm(t)
				TestOpenAIStrictDecoderRestoresOriginalContract(t)
				TestOpenAIStrictAlternativesKeepExactFieldSets(t)
				TestOpenAIStrictCoversEveryDecisionSchema(t)
				TestOpenAIStrictOnlyForHostedOpenAI(t)
				TestChatToolBoundaryPreservesPatternSearchSemantics(t)
				return
			}
			if tc.Kind == "chat_skill_context_budget" {
				TestSkillAssetsAreAddressedByCodes(t)
				TestSkillArgumentDefaultsFillOnlyMissingFields(t)
				TestReviewsGetSkillResourceSummaries(t)
				TestDecisionToolsMatchPipelinePhase(t)
				return
			}
			if tc.Kind == "chat_knowledge_research_per_document" {
				TestArchiveKnowledgeRecordsOmitIndexingMetadata(t)
				TestKnowledgeExtractResearchesOneDocumentPartByPart(t)
				TestKnowledgeExtractPartsKeepLineBoundaries(t)
				TestFolderKnowledgeAnalyzesLargeModelInCoveredPortions(t)
				TestKnowledgeFindersBringResearchTool(t)
				TestKnowledgeListCarriesOnlyAnalysisOutcome(t)
				TestMemorySearchMatchesAllWordsAndPagesThroughMany(t)
				return
			}
			if tc.Kind == "chat_table_format_in_chat" {
				TestChatTableRequestStaysInChatAnswer(t)
				return
			}
			if tc.Kind == "folder_knowledge_answer_overflow" {
				TestFolderKnowledgeOverflowContinuesInPortions(t)
				return
			}
			if tc.Kind == "folder_knowledge_unrepaired_card" {
				TestFolderKnowledgeDropsUnrepairedCardAndContinuesInPortion(t)
				return
			}
			if tc.Kind == "folder_knowledge_incomplete_ownership" {
				TestKnowledgeLinksDeriveNestingFromLineRanges(t)
				TestFolderKnowledgeResolvesOwnerIDInAnotherCase(t)
				return
			}
			if tc.Kind == "folder_knowledge_shared_skill_prefix" {
				TestFolderKnowledgePreloadsDeclaredSkillResources(t)
				TestFolderKnowledgeInputKeepsSkillMaterialAsSharedPrefix(t)
				return
			}
			if tc.Kind == "folder_knowledge_miscopied_version" {
				TestFolderKnowledgeIgnoresMiscopiedSourceVersion(t)
				TestKnowledgeEvidenceSourceReferences(t)
				return
			}
			if tc.Kind == "folder_knowledge_unknown_resource" {
				TestFolderKnowledgeUnknownResourceIsReportedToModel(t)
				return
			}
			if tc.Kind == "chat_queued_work_not_awaited" {
				TestChatQueuedBackgroundWorkIsNotAwaited(t)
				return
			}
			if tc.Kind == "llm_whitespace_runaway" {
				TestLLMRepetitionGuard(t)
				TestLLMReviewRepetitionRetriesOnlyOnce(t)
				return
			}
			if tc.Kind == "chat_product_summary_from_interpretations" {
				TestFolderKnowledgeAspectsAndObjectListing(t)
				return
			}
			if tc.Kind == "folder_knowledge_ownership_chain" {
				TestFolderKnowledgeLinksOwnersAcrossFilesInAnyOrder(t)
				TestFolderKnowledgeAnalyzesLargeModelInCoveredPortions(t)
				TestChatOffersSkillThatProducedScopeKnowledge(t)
				TestMemorySearchNamesSpaceAndSourceSkill(t)
				TestKnowledgeReanalyzeFolderKeepsMemoryUntilReplaced(t)
				return
			}
			if tc.Kind == "chat_large_table_memory_cards" {
				TestMemoryTableCardsFromExtractedSheet(t)
				TestMemorySaveStoresTableRowsAsCards(t)
				TestChatSilentPromptTimeoutRepacksUnknownWindow(t)
				return
			}
			if tc.Kind == "chat_grammar_tool_id_order" {
				TestGrammarSchemaListsDiscriminatorsFirst(t)
				TestLLMTransmitsAuthoredSchemaOrder(t)
				TestBareReviewPointsToContextSave(t)
				return
			}
			if tc.Kind == "chat_reasoning_only_response" {
				TestOpenAICompatibleReasoningOnlyStreamRetriesWithoutThinking(t)
				TestOllamaPlannerRecoversUnexpectedNativeCalls(t)
				return
			}
			if tc.Kind == "chat_batch_completed_effect_reuse" {
				TestChatBatchReusesCompletedEffectInsteadOfRejectingRepeat(t)
				return
			}
			if tc.Kind == "chat_batch_catalog_evidence" {
				TestBatchVerificationSeesOnlyActuallyOfferedCurrentContracts(t)
				return
			}
			if tc.Kind == "chat_batch_checkpoint_answer_bypass" {
				TestChatBatchMandatoryVerificationDoesNotOfferBlocked(t)
				TestChatBatchMandatoryVerificationRejectsAnswerAtDispatch(t)
				TestChatBatchContinuationReachesRequiredCheckpoint(t)
				return
			}
			if tc.Kind == "chat_goal_narrowed_at_preview" {
				TestChatDeliveryKeepsWholeGoalAcrossRestart(t)
				TestDynamicChatCorrectionRevisesModelUnderstanding(t)
				TestDynamicChatRejectsExpandedGoalBeforeExecuting(t)
				TestDynamicChatChecksActionScopeWithoutOwnerRules(t)
				TestChatGoalReviewDeferredUntilFirstExternalAction(t)
				return
			}
			if tc.Kind == "editor_response_truncated" {
				ctx, cancel := context.WithTimeout(t.Context(), 90*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "../../../regression/checks/editor-runtime-output.test.cjs")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("editor transport regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "llm_versioned_api" {
				TestVersionedCompatibleAPIEndpoints(t)
				return
			}
			if tc.Kind == "document_evidence_references" {
				TestKnowledgeEvidenceSourceReferences(t)
				TestKnowledgeEvidenceUnicodeColumns(t)
				TestFolderKnowledgeRepairsEvidenceBeforeSavingMemory(t)
				return
			}
			if tc.Kind == "folder_knowledge_repeated_resource" {
				TestFolderKnowledgeRepeatedResourceReadsStillSaveMemory(t)
				TestFolderKnowledgeRepairsEvidenceBeforeSavingMemory(t)
				return
			}
			if tc.Kind == "chat_discovery_latency" {
				TestReadyChatDiscoveryResumesAfterClaimRollbackWithoutNotify(t)
				TestChatDiscoveryContinuesWithoutWaitingForChildLease(t)
				TestPausedBackgroundReadyWorkKeepsIdleWake(t)
				TestChatConversationBypassesArchive(t)
				TestChatCapabilitiesQuestionUsesLiveCatalogWithoutArchive(t)
				return
			}
			if tc.Kind == "gitlab_review_history_cleanup" {
				TestWorkflowMRSkillSourceDeletionErasesOwnedReviewHistory(t)
				return
			}
			if tc.Kind == "gitlab_workflow_failed_manual_retry" {
				TestWorkflowMRSkillExplicitFailedRetryPreservesCheckpoint(t)
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=failed MR review|incremental review failure", "../../../plugins/gitlab/plugin.test.mjs")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("GitLab failed review recovery: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "gitlab_plugin_analysis" || tc.Kind == "gitlab_assignment_metrics" || tc.Kind == "gitlab_edited_comment" || tc.Kind == "gitlab_review_ci_revision" {
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=complete long analysis|oversized analysis|large Unicode checkpoints|task-state codec|incremental metrics|edited issue comment|comment probes rotate|previous commit pipeline", "../../../plugins/gitlab/plugin.test.mjs")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("GitLab complete analysis regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_processing_isolation" {
				TestChatIntakeQueuesMessagesWithoutExecutingTheirModels(t)
				TestChatWorkflowQueueSurvivesExhaustedBackgroundPool(t)
				TestChatPriorityPenaltyBlocksBackgroundWithFreeProviderSlot(t)
				TestProviderQueuesDoNotBlockOtherProviders(t)
				return
			}
			if tc.Kind == "chat_tool_grammar" {
				TestOllamaChatGrammarKeepsServerStringLimits(t)
				TestOllamaGrammarSchemaPreservesOrderAndOtherConstraints(t)
				TestLLMProviderErrorClassification(t)
				return
			}
			if tc.Kind == "chat_preview_source" {
				TestChatPreviewSourceRemainsReadableOnNextTurn(t)
				TestGenericPreviewAcceptsOpaqueSources(t)
				return
			}
			if tc.Kind == "chat_first_response_sections" {
				TestChatConversationBypassesArchive(t)
				TestChatSectionsStreamOnlyPublicBodyAtEveryByteBoundary(t)
				TestChatSectionsPublishBeforeEndAndKeepIntentPrivate(t)
				TestChatSectionsEscapeLiteralCurrentMarkersAndIgnoreOtherIDs(t)
				TestChatSectionsRejectInvalidFramingBeforeAnyAction(t)
				TestChatSectionsUseFreshNonceAndKeepLegacyJSONPrivate(t)
				TestChatSectionsDoNotFinishFromAShortenedSource(t)
				TestChatSectionedFirstResponseStreamsBeforeModelEnds(t)
				TestChatSectionsRetryMalformedOpeningOnce(t)
				TestChatPublicMessagesSurviveRoutingRetriesAndLaterFailure(t)
				return
			}
			if tc.Kind == "macos_chat_worker_priority" {
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=launchd runs independent jobs", "../../../platforms/macos/tests/services.test.cjs")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("macOS interactive worker scheduling: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "generated_outgoing_mail_reanalysis" {
				TestSecretaryMailExclusionSurvivesMissingReceiptsAndReconciliation(t)
				TestSecretaryMailStopsResumedAnalysisBeforeEveryStage(t)
				TestIncomingSecretaryCopyRequiresKnownDeliveryAndSender(t)
				TestExchangeReadsSecretaryMarkerOutsideMime(t)
				TestExchangeMailOriginPropertySets(t)
				return
			}
			if tc.Kind == "chat_planner_native_call_empty_answer" {
				TestOllamaPlannerRecoversUnexpectedNativeCalls(t)
				return
			}
			if tc.Kind == "chat_intermediate_messages_disappear" {
				TestChatInterruptedPublicMessagesStayInHistory(t)
				TestChatIntermediateActionsAppendWithoutInternalDetails(t)
				TestChatPublicPlannerProgressSurvivesFailedDecision(t)
				return
			}
			if tc.Kind == "chat_exhaustive_source_route" {
				TestChatExhaustiveSourceIntentCannotUseSnippetOnlyAnswer(t)
				TestChatSelectedSkillRouteKeepsCompleteSourceScope(t)
				TestChatAutomaticSkillRouteKeepsCompleteSourceScope(t)
				return
			}
			if tc.Kind == "chat_spreadsheet_wrong_sum" {
				TestChatFinalIntegerSumCannotPassWithWrongResult(t)
				return
			}
			if tc.Kind == "chat_memo_invented_deadline" {
				TestArtifactTextRejectsInventedDeadlineAndRechecksRevision(t)
				return
			}
			if tc.Kind == "chat_memory_truncated_card_coverage" {
				TestChatRejectedCoverageAllowsSourceReadsWithSavedEvidence(t)
				TestChatCoverageRepairReadsCardAfterRestartAndClearsPendingRepair(t)
				TestMemorySearchSeparatesEntryPaginationFromOmittedCardText(t)
				TestMemoryCardReaderReassemblesRequestedCardWithUnicodeCursors(t)
				TestMemoryCardQueryReportsActualTextCoverageAndMiss(t)
				TestMemoryCardCoverageMetadataSurvivesOldObservationCompaction(t)
				return
			}
			if tc.Kind == "chat_context_preparation_overflow" {
				TestChatSourceCoverageClosedChainsAreStructuralFacts(t)
				TestChatSourceCoverageRejectsGapsAndChangedFilters(t)
				TestChatSourceCoverageDoesNotProveCardContent(t)
				TestChatClosedSourcePageViewPreservesFactsAndPendingWork(t)
				TestGrammarReviewVerdictHasFailureOnlyIssues(t)

				TestChatLegacyEmptyReplyBatchRetiresWithoutVerificationClaim(t)
				TestChatUnchangedPlanKeepsVerifiedAssessment(t)
				TestChatLegacyMarkdownReplyIsAssessment(t)
				TestChatCompletionReviewUsesSourcesInsteadOfPriorBatchVerdicts(t)

				TestChatFacetReadbackIndexKeepsPrimaryFactsAndFreshMetadataRead(t)
				TestChatFinalFacetMetadataIsCompactBeforeAnyBudgetRefusal(t)
				TestChatFinalEvidenceKeepsArchivedStepReader(t)
				TestChatFinalEvidenceExcludesPriorPassedRationale(t)
				TestChatFacetValueSetRulesFollowSourceEvidence(t)
				TestLLMInputEstimateCountsPromptInsteadOfTransportEscapes(t)
				TestChatContextKeepsFacetFactsBeforeAddressableCopies(t)
				TestChatContextKeepsSourcesBeforeArchivedStepSummaries(t)
				TestChatFacetCardMetadataCompactionKeepsExactTextsAndPartialRanges(t)
				TestChatFacetCardMetadataCompactionPreservesDuplicateKeys(t)
				TestChatFacetCompactionIndexesEmptyObjectsAndRepeatedInstructions(t)
				TestChatContextPacksDirectPreparations(t)
				TestChatPreparationIndexSeparatesReadProofFromVisibleFacts(t)
				TestChatContextDeduplicatesBodiesWithoutRemovingExecutions(t)
				TestChatContextDoesNotMergeDifferentResultsOrCalls(t)
				TestChatAssessmentKeepsEvidenceBeforeUnusedToolContracts(t)
				return
			}
			if tc.Kind == "chat_rejected_read_batch_replay" {
				TestChatRejectedReadBatchCannotRestartIdenticalCalls(t)
				TestChatRejectedReadBatchAllowsCorrectionsAndFreshReads(t)
				TestGrammarToolArgumentsKeepFiltersAfterScope(t)
				return
			}
			if tc.Kind == "chat_named_contract_verification" {
				TestBatchVerificationGetsNamedOfferedSchema(t)
				TestBatchVerificationSeesOnlyActuallyOfferedCurrentContracts(t)
				TestReviewsGetSkillResourceSummaries(t)
				return
			}

			if tc.Kind == "chat_knowledge_source_continuation" {
				TestChatKnowledgeFacetViewKeepsFactsAndSourceContinuation(t)
				TestKnowledgeObjectNextPageKeepsScopeAndAspect(t)
				TestKnowledgeObjectListingUsesSourceLevelDictionary(t)
				TestKnowledgeObjectReferenceCannotEraseKnownOwnership(t)
				TestChatContextStopsCompactingWhenEvidenceFits(t)
				return
			}
			if tc.Kind == "chat_artifact_delivery_fallback" {
				TestArtifactDeliveryPrefersTypedRenderPath(t)
				TestArtifactDeliveryReadableAndDownloadFallbacks(t)
				TestArtifactDeliveryCannotSubstituteWorkingJSONForRequestedFile(t)
				TestCoreFallbackPresentationStoresScopedSource(t)
				TestCoreFallbackPresentationRejectsInvalidTextAndForeignFiles(t)
				return
			}
			if tc.Kind == "chat_artifact_technical_failure" {
				TestChatHistoricalArtifactFailureHidesTechnicalDetails(t)
				TestChatHistoricalCompletionPauseHidesProtocolButKeepsEvidence(t)
				TestChatPublicFailurePreservesRequestedContent(t)
				return
			}
			if tc.Kind == "chat_artifact_internal_layout_repair" {
				TestArtifactRepairKeepsFormattingWorkInternal(t)
				TestArtifactRepairRetainsOriginalDiagnosticAndAttemptHistory(t)
				TestArtifactRepairRechecksChangedValueBeforeAssemblyAndShow(t)
				return
			}
			if tc.Kind == "chat_delete_artifact_revisions" {
				TestChatDeleteSessionWithArtifactRevisionsAndPreviews(t)
				return
			}
			if tc.Kind == "chat_confirmations_not_in_review" {
				TestChatReviewsStayInChat(t)
				TestReviewContainsOnlyExplicitWorkflowConfirmations(t)
				TestWorkflowSimulationReviewIsolationAndResume(t)
				return
			}
			if tc.Kind == "chat_confirmation_missing_proposal" {
				TestChatConfirmationProposalIsRequiredAndVisible(t)
				TestChatOldEmptyConfirmationReturnsToPlanner(t)
				return
			}
			if tc.Kind == "chat_review_missing_candidates" {
				TestChatReviewCandidateDescriptionsReachDialogueAndSuggestions(t)
				TestSingleChatComposerControlsPauseReviewAndCancel(t)
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=review from AI chat|review offers choices", "../../../platforms/web/tests/ui.test.cjs")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("chat review choices UI: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_saved_working_discussion" {
				TestAllChatCallsReceiveSavedWorkingIndex(t)
				return
			}
			if tc.Kind == "generic_artifact_preview" {
				TestGenericPreviewAcceptsOpaqueSources(t)
				TestGenericContextPatchFeedsOpaqueRenderer(t)
				TestChatContextOverviewIndexesAnyJSONCollection(t)
				TestSkillOptionalProviderDoesNotBlockOtherFormats(t)
				TestPlantUMLPreviewComposesWithAnotherPlugin(t)
				TestMermaidPreviewComposesWithAnotherPlugin(t)
				return
			}
			if tc.Kind == "office_layout_policy" {
				TestOfficePresentationLayoutPolicy(t)
				return
			}
			if tc.Kind == "office_explicit_title" {
				TestOfficeExplicitTitleDoesNotDuplicate(t)
				return
			}
			if tc.Kind == "office_text_fit_guidance" {
				TestOfficeMeasuredTextFitRecovery(t)
				return
			}
			if tc.Kind == "office_filled_text_blocks" {
				TestOfficeFilledTextBlocks(t)
				return
			}
			if tc.Kind == "office_native_line_spacing" {
				TestOfficeMeasuredTextFitRecovery(t)
				TestOfficeFilledTextBlocks(t)
				return
			}
			if tc.Kind == "confluence_pptx_ole_extraction" {
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=Confluence PPTX extraction", filepath.Join("..", "..", "..", "plugins", "office", "engine.test.mjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("Confluence Office extraction regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "plugin_input_diagnostics" {
				TestOfficePublicInputDiagnostics(t)
				return
			}
			if tc.Kind == "chat_completion_unchanged_progress" {
				TestChatDeliveryCheckpointIgnoresReadsAndFailedEffects(t)
				TestChatDeliveryCheckpointEndsPreviewAndRetainsIndependentReview(t)
				TestChatDeliveryCheckpointIsScopedAndNewUpdatesInvalidateIt(t)
				return
			}
			if tc.Kind == "chat_invalid_continuation" {
				TestChatIntentWireUsesServerScopedTaskCandidates(t)
				TestChatInvalidTaskSelectionKeepsCurrentMessageAndIsolation(t)
				TestChatClarificationSurvivesInventedContinuation(t)
				return
			}
			if tc.Kind == "chat_checkpoint_context_overload" {
				TestDocumentReviewsRetainPrimarySourceDespiteLossySummary(t)
				return
			}
			if tc.Kind == "chat_preview_delivery_loop" {
				TestChatDeliveryCheckpointEndsPreviewAndRetainsIndependentReview(t)
				TestChatDeliveryCheckpointIsScopedAndNewUpdatesInvalidateIt(t)
				TestChatDeliveryCheckpointRecordsDeliveredSourcePages(t)
				return
			}
			if tc.Kind == "chat_latest_saved_state_hidden" {
				TestChatModelSeesSavedRevisionsWithoutBodies(t)
				return
			}
			if tc.Kind == "presentation_text_font_metrics" {
				TestPresentationTextFitsActualFonts(t)
				return
			}
			if tc.Kind == "plugin_context_schema_diagnostics" {
				TestPluginContextSchemaErrorsExplainActualLimit(t)
				return
			}
			if tc.Kind == "chat_goal_review_recency" {
				TestChatGoalReviewKeepsRecentDialogueInsteadOfUnrelatedRecall(t)
				TestDynamicChatNewRequestDoesNotInheritPriorParticipants(t)
				return
			}
			if tc.Kind == "chat_tool_argument_crosswire" {
				TestDynamicChatParallelReviewPauseAndClarification(t)
				TestChatToolSchemaSeparatesSelectionFromArgumentValidation(t)
				TestWorkflowSchemaProblemNamesArgumentPath(t)
				TestChatFreeTextClarificationRevisesGoalAndMemory(t)
				return
			}
			if tc.Kind == "chat_context_semantic_scope" {
				TestChatClarificationReceivesCapabilitiesAndResumesReview(t)
				TestChatFreeTextClarificationRevisesGoalAndMemory(t)
				TestChatContextSemanticIsolationAndVersions(t)
				TestChatContextRelevanceSelectionCachesAndRejectsForeignIDs(t)
				TestChatContextDeletionWinsAgainstInFlightEmbedding(t)
				TestChatContextDeletionWinsAgainstQueryVectorCache(t)
				TestChatContextFileFragmentsFallbackAndRelease(t)
				TestChatDecisionConstraintsOutrankLongApprovalLedger(t)
				TestChatDecisionAssistantProposalCannotConfirmItself(t)
				TestChatDecisionSourceEditInvalidatesStoredSummaryAndSearch(t)
				TestChatDecisionsSurviveRestartAndCompactionWithProvenance(t)
				TestLargeWorkingContextFiftyPagesAndPartialRead(t)
				TestChatMemoryToolsSaveDecisionsAndClearOnlyCommonKnowledge(t)
				TestExplicitGlobalMemorySurvivesConversationDeletion(t)
				return
			}
			if tc.Kind == "chat_context_overview_loop" {
				TestChatContextIndexIncludesGraphicsAndKeepsParallelReads(t)
				TestRepeatedContextOverviewDirectsTheAgentToPageInsteadOfPausing(t)
				return
			}
			if tc.Kind == "presentation_chart_theme_palette" {
				TestPresentationChartsRespectThemePalette(t)
				return
			}
			if tc.Kind == "chat_presentation_source_coverage" {
				TestPresentationSourceNotesRoundTrip(t)
				return
			}
			if tc.Kind == "chat_presentation_file_transport" {
				TestBinaryToolCompletionAboveOldJSONLimit(t)
				TestPluginWorkspaceAcceptsTwoGiBAndCoreOwnsSnapshot(t)
				TestPluginWorkspaceCopiesInputAndRejectsForeignOutput(t)
				TestPluginWorkspaceNodeIsolationAndPersistentCache(t)
				TestPluginFileCleanupRetainsSessionsAndReleasesOrphans(t)
				TestStoppedFilePluginMakesLeasedCallFailWithoutWaitingForExpiry(t)
				return
			}
			if tc.Kind == "chat_presentation_skill_continuation" {
				TestChatCompletionReviewKeepsOneSkillMethodAndActualEvidence(t)
				TestSavedArtifactRestoresSkillAcrossTurnsAndServerRestart(t)
				TestSkillMethodUpdateKeepsUnchangedAssetReferences(t)
				return
			}
			if tc.Kind == "chat_partial_preview_full_draft" {
				TestPreviewCompletionReviewUsesSavedDraftScope(t)
				return
			}
			if tc.Kind == "mts_chat_summary_markdown" {
				TestChatSummaryPresentationDoesNotReinterpretText(t)
				TestLegacyChatSummaryHasStructuredPresentationWithoutReanalysis(t)
				TestChatSummaryMarkdownSurvivesGenerationAndRead(t)
				cmd := exec.CommandContext(t.Context(), "node", "--test", "--test-name-pattern=MTS chat summary renders Markdown", "../../../platforms/web/tests/ui.test.cjs")
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("chat summary browser regression: %v\n%s", err, out)
				}
				return
			}
			if tc.Kind == "chat_auto_compaction" {
				TestChatCompactionCancellationDoesNotWriteCheckpoint(t)
				TestChatAutoCompactionRetainsOldFactsRecentCorrectionsAndRestart(t)
				TestChatAutoCompactionReadsLongSourceSequentially(t)
				TestChatAutoCompactionStartsBeforeHistoryIndexDropsDetails(t)
				TestChatCompactionRejectsInventedQuotesAndPreservesAuthorship(t)
				TestChatCompactionFailureKeepsHistoryAndResetInvalidatesCheckpoint(t)
				TestChatCompactedHistoryReaderIsPaginatedAndSessionScoped(t)
				return
			}
			if tc.Kind == "chat_memory_forget" {
				TestMemoryForgetScopesRevisionAndTombstones(t)
				TestChatCanForgetSelectedMemoryThroughToolWorkflow(t)
				return
			}
			if tc.Kind == "chat_memory_targeted_read" {
				TestMemoryReadLocatesFactBeyondFirstPage(t)
				return
			}
			if tc.Kind == "chat_long_source_search_limit" {
				TestLongChatSourceUsesToolsInsteadOfArchiveSearch(t)
				return
			}
			if tc.Kind == "chat_retry_after_tools_installed" {
				TestChatContextFollowsModelTokensAndRetainsSourcePointers(t)
				TestChatSourcePagesPreserveUnicodeNewlinesAndIsolation(t)
				TestChatTaskStateSurvivesRestartAndCoverageRequiresWholeSource(t)
				TestChatRemoteContextRepackingLearnsFromRefusalWithoutLosingSource(t)
				TestChatCannotFinishFromAnUnreadContinuedSource(t)
				TestChatTaskSourcesSurviveBeyondTheRecentHistoryIndex(t)
				TestChatContextCompactionKeepsOriginalReaderAndCursor(t)
				TestChatContextRetainsTheNewlyDiscoveredToolContract(t)
				TestChatFollowupKeepsLongUserRequestWithCapabilityRefusal(t)
				TestChatHistoryNeverRetainsAnOrphanedAssistantReply(t)
				TestChatRetryRoutesWithLongSavedSourceInsteadOfArchiveSearch(t)
				TestDynamicChatNewRequestDoesNotInheritPriorParticipants(t)
				return
			}
			if tc.Kind == "chat_notify_delivery" {
				TestChatLiveWaitsForCommittedChangesWithoutPolling(t)
				TestWorkflowNotificationDeliversSavedChatWithoutIdlePolling(t)
				TestChatReadyAgentContinuationDoesNotWaitTwoSeconds(t)
				TestQueuedChatStreamsProgressAndModelAnswer(t)
				return
			}
			if tc.Kind == "chat_archive_chronology" {
				TestNaturalMeetingQuestionDoesNotFillArchiveLimitWithQuestionWords(t)
				TestLiteralArchiveTopicKeepsWordsUsedAsQuestionQualifiers(t)
				TestChatLatestMeetingSelectionKeepsPrimarySourceChronology(t)
				TestChatRecoveredFollowupDoesNotClaimAllSearchWasLexical(t)
				TestStaleSemanticSearchWarningDoesNotEnterChatHistory(t)
				return
			}
			if tc.Kind == "chat_search_evidence" {
				TestChatEmptySelectionPassesSearchEvidenceToConversation(t)
				TestChatAbbreviationFollowupSearchesArchiveAndKeepsProjectScope(t)
				TestChatAsksRAGForMissingEvidence(t)
				return
			}
			if tc.Kind == "chat_delete_draft" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=deleting the last chat|failed sending retains the new conversation draft|chat conversations can be|failed chat deletion|conversation drafts stay separate", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("chat deletion draft regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_new_conversation_draft" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=new conversation locks", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("new chat draft regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "desktop_edit_context_menu" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", filepath.Join("..", "..", "..", "platforms", "macos", "tests", "context-menu.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("desktop editing menu regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "thread_chat_navigation" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=floating AI button opens a fresh contextual session from thread", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("thread chat navigation regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_message_markdown" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=chat message Markdown", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("chat message Markdown regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_generated_file_link" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=generated file answer|Markdown and source URLs", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("generated file link regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "generated_file_native_open" || tc.Kind == "office_presentation_generation" {
				var args []string
				if tc.Kind == "generated_file_native_open" {
					TestBinaryToolTemporaryDraftsSurviveRevisions(t)
					args = []string{"--test", filepath.Join("..", "..", "..", "platforms", "macos", "tests", "generated-files.test.cjs")}
				} else {
					TestDocumentReviewsRetainPrimarySourceDespiteLossySummary(t)
					args = []string{"--test", "--test-name-pattern=PPTX explicit layout", filepath.Join("..", "..", "..", "plugins", "office", "engine.test.mjs")}
				}
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				if output, err := exec.CommandContext(ctx, "node", args...).CombinedOutput(); err != nil {
					t.Fatalf("generated document regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_paused_clock" {
				TestChatWorkStateAndElapsedAnchorStreamWithoutNewProgress(t)
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=paused request clock", filepath.Join("..", "..", "..", "platforms", "web", "tests", "object-chat.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("paused clock regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "office_binary_host_io" {
				TestBinaryToolHostOwnsFilesAndCompletionReplay(t)
				TestBinaryToolRejectsCancelledExpiredAndUndeclaredOutput(t)
				TestBinaryToolCannotReadOrWriteHostFilesystem(t)
				TestSourceDocumentUsesBinaryConverter(t)
				TestSourceDocumentExpiresAndCancelsConversion(t)
				TestOfficeBundledRuntimeThroughToolCatalog(t)
				return
			}
			if tc.Kind == "chat_summary_watchdog_loop" {
				TestSlowChatSummarySurvivesWatchdogRecovery(t)
				TestNewChatMessageDuringSummaryRemainsPendingForNextWholePass(t)
				return
			}
			if tc.Kind == "knowledge_analysis_presentation" {
				TestKnowledgeAnalysisMarkdownPreservesRawAndPagination(t)
				TestKnowledgeMarkdownMeetingAndOrdinaryDocuments(t)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=knowledge renders|knowledge pagination|knowledge direct", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("knowledge presentation/navigation regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "llm_legacy_connection_visibility" {
				TestLegacyLLMConnectionSurvivesHistoricalUpgrade(t)
				TestLegacyLLMConnectionSurvivesDefaultSwitch(t)
				TestLegacyLLMConnectionPreservesFileInheritance(t)
				TestLegacyLLMConnectionEditScopesCredentials(t)
				TestLegacyLLMDefaultsStayVisibleWithBundledRuntime(t)
				return
			}
			if tc.Kind == "worker_main_heartbeat" {
				TestWorkerMainStatusUsesIndependentHeartbeat(t)
				TestWorkerWatchdogStatusDoesNotReportMissingHeartbeatHealthy(t)
				return
			}
			if tc.Kind == "tool_catalog_embedding_deadline" {
				TestToolCatalogSlowEmbeddingMakesProgress(t)
				TestToolCatalogColdSearchDoesNotBuildVectors(t)
				TestToolSearchIndexesIncrementallyAndReusesContractVectors(t)
				return
			}
			if tc.Kind == "support_schema_compatibility" {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "python3", filepath.Join("..", "..", "..", "tools", "support", "test-database.py"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("support schema compatibility: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "llm_response_language" {
				TestLLMUsesSelectedResponseLanguage(t)
				TestLLMLanguageChangeInvalidatesCheckpoint(t)
				return
			}
			if tc.Kind == "chat_calendar_access" {
				TestChatCalendarAvailabilityUsesToolsWithoutInvitations(t)
				TestExchangeAvailabilityPartialUnknownAndDeterministicSlots(t)
				return
			}
			if tc.Kind == "chat_agent_no_progress" {
				TestDynamicChatNoProgressPausesAcrossRestart(t)
				TestDynamicChatProgressWarningRecoversWithTool(t)
				TestDynamicChatAwaitsCorrelatedRepliesAcrossRestart(t)
				return
			}
			if tc.Kind == "chat_model_understanding" {
				TestDynamicChatRejectsExpandedGoalBeforeExecuting(t)
				TestDynamicChatPlanRequiresExecutableAction(t)
				TestDynamicChatModelDefinesGoalAndCriteriaAcrossRestart(t)
				TestDynamicChatRequiresModelCompletionAssessment(t)
				TestDynamicChatCorrectionRevisesModelUnderstanding(t)
				TestDynamicChatChecksActionScopeWithoutOwnerRules(t)
				TestChatCalendarAvailabilityUsesToolsWithoutInvitations(t)
				return
			}
			if tc.Kind == "chat_tool_discovery_subset" {
				TestDynamicChatDiscoversAddressBookOutsideToolSubset(t)
				return
			}
			if tc.Kind == "chat_confluence_url_read" {
				TestChatConfluenceURLReadsPluginBeforeArchive(t)
				ctx, cancel := context.WithTimeout(t.Context(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "../../../plugins/confluence/reading.test.mjs")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("Confluence direct page reading: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_tool_call_contract" {
				TestDynamicChatPlanRequiresExecutableAction(t)
				TestDynamicChatRequiresModelCompletionAssessment(t)
				TestDynamicChatBlockedShowsBasis(t)
				TestDynamicChatNoProgressPausesAcrossRestart(t)
				return
			}
			if tc.Kind == "skill_resource_read_loop" {
				TestSkillInventoryKeepsResourceIDsForStepModel(t)
				TestSkillUnicodeResourcePagesReachChatWithoutReadLoop(t)
				TestSkillOldResourcePageRetainsFileCursor(t)
				return
			}
			if tc.Kind == "office_result_search_loop" {
				TestOfficeResultSearchSkipsUnrelatedPages(t)
				TestOfficeResultPagingExcludesAccumulatedWorkflowContext(t)
				return
			}
			if tc.Kind == "chat_result_pages" {
				TestDynamicChatReadsLargeUnicodeResultPages(t)
				TestDynamicChatOldPageRetainsOriginalCursor(t)
				return
			}
			if tc.Kind == "tool_results_timezone" {
				TestToolResultsUseConfiguredTimezoneAcrossCatalog(t)
				TestDynamicChatToolTimezoneNeedsNoModelConversion(t)
				TestToolResultPagesLocalizeBeforePagination(t)
				TestToolCatalogPluginContractAndOutputValidation(t)
				TestDynamicChatReadsLargeUnicodeResultPages(t)
				return
			}
			if tc.Kind == "chat_current_request_scope" {
				TestDynamicChatNewRequestDoesNotInheritPriorParticipants(t)
				TestDynamicChatHistoryReferencesAreExplicitAndBounded(t)
				TestDynamicChatOldGoalReviewFeedbackIsRetiredOnce(t)
				return
			}
			if tc.Kind == "chat_current_completion_evidence" {
				TestDynamicChatRejectsHistoryAnswerWithoutCurrentEvidence(t)
				TestDynamicChatCompletionReviewChecksCurrentSlotFacts(t)
				TestDynamicChatUnverifiedCompletionHasBoundedRetries(t)
				TestDynamicChatCatalogLookupCanCompleteWithSearchEvidence(t)
				TestToolCalendarDatesAreComputedWithoutModelArithmetic(t)
				return
			}
			if tc.Kind == "chat_detailed_progress" {
				TestDynamicChatProgressShowsConcreteToolDetails(t)
				TestDynamicChatLiveDetailsSurviveWriterRestart(t)
				TestQueuedChatStreamsProgressAndModelAnswer(t)
				TestChatWorkStateAndElapsedAnchorStreamWithoutNewProgress(t)
				TestChatWorkStateWaitsForUserInsteadOfClaimingWork(t)
				return
			}
			if tc.Kind == "calendar_boundary_confirmation_loop" {
				TestCalendarCreationIgnoresAdjacentEventsButBlocksOverlap(t)
				TestChatConfirmationReturnsExplicitDecisionAcrossRestart(t)
				return
			}
			if tc.Kind == "calendar_approval_details" {
				TestCalendarApprovalShowsEffectiveParametersAndBindsExecution(t)
				TestDynamicChatCalendarGatePresentsDetailsInDialogue(t)
				return
			}
			if tc.Kind == "calendar_drafts_timezone" {
				TestCalendarDraftRuleOverridesInvitationsAtEveryStage(t)
				return
			}
			if tc.Kind == "calendar_markdown_body" {
				TestCalendarEventMarkdownSurvivesEWS(t)
				TestCalendarEventPlainAndEmptyBodyRemainReadable(t)
				return
			}
			if tc.Kind == "meeting_summary_organizer_recipient" {
				TestMeetingSummaryRecipientsIncludeOrganizerExceptSender(t)
				TestMeetingSummaryManualMailSendsRegardlessOfAutomation(t)
				return
			}
			if tc.Kind == "chat_followup_meeting_efficiency" {
				TestChatFollowupReviewContextsRetainGroundingWithoutTranscript(t)
				TestChatCompactMeetingSourceRemainsReadableOnDemand(t)
				return
			}
			if tc.Kind == "calendar_ranked_daily_search" {
				TestCalendarBestDayUsesExactBoundariesAndReportsBlockers(t)
				TestCalendarFindTimeRanksFiftyPeopleAndResumesWithoutRawCalendars(t)
				return
			}
			if tc.Kind == "chat_preflight_retry_blocked" {
				TestDynamicChatDeniedActionCanRetryAfterApprovalButExecutedActionCannot(t)
				TestDynamicChatBlockedCompletionChecksBlockerInsteadOfAchievement(t)
				TestChatCompletionFeedbackRevisionRetiresOldIssuesOnce(t)
				TestChatCompletionRevisionRetiresOnlyUnstartedDuplicateErrors(t)
				return
			}
			if tc.Kind == "outgoing_mail_draft_rule" {
				TestOutgoingMailDraftPolicyOverridesWorkflowAndQueuedSend(t)
				TestOutgoingPeopleDraftDoesNotStartReplyWait(t)
				TestOutgoingDraftRuleCoversMeetingSummaryWithoutEnablingAutomation(t)
				return
			}
			if tc.Kind == "calendar_working_hours_and_status_filter" {
				TestCalendarSlotsExcludeReportedEveningWindow(t)
				TestCalendarSlotsIntersectSchedulesTimezonesAndBreaks(t)
				TestCalendarSlotsUnknownWorkingHoursAreIncomplete(t)
				TestCalendarSlotsHandleDaylightSavingAndOvernightWork(t)
				TestCalendarSlotsExplicitStatusFilters(t)
				TestCalendarSlotsLegacyWorkflowStatusDefaults(t)
				TestExchangeAvailabilityPartialUnknownAndDeterministicSlots(t)
				TestChatCalendarAvailabilityUsesToolsWithoutInvitations(t)
				return
			}
			if tc.Kind == "meeting_result_empty_tasks" {
				TestMeetingResultsDoNotBecomeFallbackTasks(t)
				TestQueuedMeetingFallbackDoesNotCreateTask(t)
				TestEmptyMeetingTaskMigrationPreservesUserWork(t)
				TestFallbackRetainsOriginalSourceEvent(t)
				return
			}
			if tc.Kind == "task_order_on_view" {
				TestTaskListOrderSurvivesViewingAndRefresh(t)
				return
			}
			if tc.Kind == "transcript_calendar_link_before_analysis" {
				TestTranscriptImportLinksBeforeAnalysisAndRepairsReplay(t)
				TestTranscriptCalendarBackfillPreservesAmbiguityAndAnalysis(t)
				TestTranscriptCalendarBackfillAdvancesPastUnmatchedBatch(t)
				TestEndlessRoomImportsTranscriptListWithoutActivitySession(t)
				return
			}
			if tc.Kind == "workflow_abandoned_claim" {
				TestWorkflowAbandonedClaimRecoversWithoutRepeatingCompletedSteps(t)
				TestWorkflowActiveTransactionPreventsLeaseRecovery(t)
				TestWorkflowFreshClaimBoundedAndFormerOwnerCannotRecordFailure(t)
				return
			}
			if tc.Kind == "worker_watchdog_recovery" {
				TestWorkerWatchdogRecoversAbandonedFinalizationAndMailQueue(t)
				TestWorkerWatchdogNeverReclaimsLockedActiveWork(t)
				TestWorkerWatchdogHonorsPauseAndUnknownExternalEffects(t)
				TestWorkerWatchdogIndependentPoolSurvivesWorkerPoolExhaustion(t)
				TestWorkerWatchdogCancelsUnresponsiveCallAndKeepsLongLLM(t)
				TestWorkerWatchdogRequestsProcessRestartForNonCooperativeCall(t)
				TestWorkerWatchdogQueueIdleIsBoundedAndExpectedWaitIsHealthy(t)
				TestWorkerWatchdogProviderIsolationAndIntentionalWait(t)
				TestWorkerWatchdogPanicEscalationAndRestartLatch(t)
				TestWorkerWatchdogStatusDoesNotReportMissingHeartbeatHealthy(t)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "go", "test", "-race", "./cmd/improver", "-run", "^TestWorkerSupervisor", "-count=1")
				cmd.Dir = filepath.Join("..", "..")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("worker supervisor recovery: %v\n%s", err, output)
				}
				cmd = exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=watchdog status", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("watchdog status: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_intent_provider_wait" {
				TestChatIntentReportsProviderQueueAndResumes(t)
				TestFixedLLMQueueObserverStopsOnCancellation(t)
				TestChatLLMPriorityAcrossProcessesAndDocumentStages(t)
				return
			}
			if tc.Kind == "address_book_recipients" {
				TestAddressBookLocalFirstAndExchangeImport(t)
				TestAddressBookChecksEveryProviderAndPreservesAmbiguity(t)
				TestAddressBookFailuresAndTruncationCannotCreateFalseUniquePerson(t)
				TestAddressBookExplicitEmailCannotBeReplacedByName(t)
				TestAddressBookChatFindsRealRecipientsWithoutInventedEmail(t)
				TestPluginAddressBookRunsVerifiedScopedSDKAndImportsContact(t)
				TestAddressBookWorkflowToolIsReadOnlyAndSimulationDoesNotSearch(t)
				return
			}
			if tc.Kind == "realtime_offline_banner" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=fresh status after returning|initial page checks status|brief reconnects|suspending a hidden", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("realtime connectivity banner: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "stalled_processing_diagnostic" {
				TestStalledProcessingRemainsDiagnostic(t)
				return
			}
			if tc.Kind == "queued_workflow_processing_status" {
				TestQueuedWorkflowIsNotStuckProcessing(t)
				return
			}
			if tc.Kind == "lmstudio_stream_context_error" {
				TestLMStudioContextErrorInSuccessfulHTTPStream(t)
				TestLMStudioBackendFailureIsNotFormatError(t)
				return
			}
			if tc.Kind == "llm_unbounded_output" {
				TestRemoteLLMDoesNotCapAnswerOrRejectEstimatedContext(t)
				TestLLMAutomaticTokenLimitDoesNotRestartGeneration(t)
				return
			}
			if tc.Kind == "review_workflow_only" {
				TestReviewContainsOnlyExplicitWorkflowConfirmations(t)
				TestImplicitReviewMigrationPreservesTasksAndExplicitReviews(t)
				return
			}
			if tc.Kind == "review_semantic_content" {
				TestReviewSemanticFieldsAutosaveAndProtectedParameters(t)
				TestReviewMailFieldEditKeepsOtherPayloadAndDecisionRevision(t)
				TestReviewStructuredSemanticContent(t)
				TestReviewOptionalSourceURL(t)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=review displays semantic|review popup|review displays an optional", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("semantic review UI regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "terminology_manual_dictionary" {
				TestTerminologyCorrespondenceDoesNotPopulateDictionary(t)
				TestTerminologyDoesNotScanDocuments(t)
				TestDictionaryPronunciationsCalculatedOnlyOnAddition(t)
				TestDictionaryCalculatedReadingsAreEditableWithoutRecalculation(t)
				TestDictionaryImportMergesWithoutDeletingMissingWords(t)
				TestDictionaryClearRequiresConfirmationAndExportRestoresIt(t)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", filepath.Join("..", "..", "..", "platforms", "web", "tests", "terminology.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("manual dictionary UI regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "terminology_pronunciation" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete terminology regression case")
				}
				TestTermCorrectionPreservesTranscriptStructure(t)
				TestGeneratedPronunciationOnlySuggestsNearMatch(t)
				TestTerminologyCorrectionDoesNotLearnFromTranscript(t)
				return
			}
			if tc.Kind == "processing_progress" {
				TestProcessingProgressIncludesTerminalErrors(t)
				return
			}
			if tc.Kind == "llama_runtime_gpu_recovery" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete llama.cpp GPU recovery regression case")
				}
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=watchdog|GPU recovery|GPU watchdog|absent GPU|explicit CPU|concurrent GPU|embedding deactivation",
					filepath.Join("..", "..", "..", "platforms", "macos", "tests", "llama-runtime.test.cjs"),
					filepath.Join("..", "..", "..", "platforms", "macos", "tests", "embedding.test.cjs"),
					filepath.Join("..", "..", "..", "platforms", "macos", "tests", "local-models.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("llama.cpp GPU recovery regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "workflow_unchanged_template_updates" {
				TestWorkflowUnmodifiedMigratedTemplateUpdatesDirectly(t)
				TestWorkflowSameTemplateKeepsVersionAndRefreshesNewRunPins(t)
				TestWorkflowIdenticalPublishDoesNotCreateVersion(t)
				TestWorkflowPendingUntouchedUpdateIsRepaired(t)
				TestWorkflowPublishedEditIsNotReplaced(t)
				TestWorkflowMetadataUpdateKeepsGraphVersion(t)
				return
			}
			if tc.Kind == "llm_maximum_meeting_budget" {
				t.Run("output", TestLLMServerOwnedContextAndUnlimitedOutput)
				t.Run("meeting", TestLLMMeetingPreservesServerContext)
				t.Run("no_restart", TestLLMAutomaticTokenLimitDoesNotRestartGeneration)
				t.Run("repetition", TestLLMRepetitiveStreamStopsBeforeSuccess)
				t.Run("continuation", TestStreamedAnalysisStopsTerminalContinuation)
				t.Run("wire_overhead", TestLLMLargeStreamEnvelopesDoNotTruncateContextBudget)
				return
			}
			if tc.Kind == "confluence_pdf_null_text" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=NUL|rejection and timeouts", filepath.Join("..", "..", "..", "plugins", "confluence", "knowledge.test.mjs"), filepath.Join("..", "..", "..", "plugins", "confluence", "plugin.test.mjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("Confluence PDF text regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "confluence_permanent_workflow_palette" {
				TestWorkflowConfluencePermanentPaletteAndConnection(t)
				return
			}
			if tc.Kind == "tool_catalog_source_availability" {
				TestWorkflowConfluencePermanentPaletteAndConnection(t)
				TestToolCatalogRequiresConnectedSources(t)
				TestToolCatalogStandaloneAndFunctionDependencies(t)
				return
			}
			if tc.Kind == "meeting_result_workflow_action_visibility" {
				TestWorkflowMeetingResultActionPublicationNotification(t)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=meeting result workflow action", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("result action UI regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "workflow_update_conflict_set_changes" {
				TestWorkflowUpdateStructuralConflictPreviewAndApply(t)
				return
			}
			if tc.Kind == "workflow_publication_set_fields" {
				TestWorkflowSetEnvelopeFields(t)
				TestWorkflowConfluencePermanentPaletteAndConnection(t)
				return
			}
			if tc.Kind == "meeting_participant_roles" {
				TestMeetingSummaryDoesNotInferParticipantRoles(t)
				return
			}
			if tc.Kind == "chat_analytics" {
				TestChatAnalyticsFullCountsAndSenderFilters(t)
				TestChatAnalyticsMeetingDeduplicationAndRouting(t)
				return
			}
			if tc.Kind == "llm_error_exchanges" {
				TestLLMErrorExchangeSurvivesRollback(t)
				TestLLMErrorExchangeRecordsHTTPRetryAndPartialStream(t)
				TestLLMErrorCaptureLimitAndRetention(t)
				return
			}
			if tc.Kind == "llm_live_debug" {
				TestLLMDebugHubHasNoHistoryAndNeverBlocksModel(t)
				TestLLMDebugLiveStreamIncludesAllCallsAndPersistsNothing(t)
				return
			}
			if tc.Kind == "lmstudio_live_reasoning" {
				TestLMStudioDebugStreamsReasoningBeforeAnswer(t)
				return
			}
			if tc.Kind == "workflow_saved_confirmation" {
				TestChatWorkflowSummaryPublicationRoutesBeforeArchive(t)
				return
			}
			if tc.Kind == "chat_workflow_management" {
				TestChatWorkflowCreateActivateAndReplay(t)
				TestChatWorkflowFindsUnnamedProcessAndPreservesStages(t)
				TestChatWorkflowClarifiesBeforeCreatingAndDiscoversSource(t)
				TestChatWorkflowArchiveSuggestionCannotAuthorizeChanges(t)
				TestChatWorkflowInvalidGraphDoesNotPersist(t)
				TestChatWorkflowConcurrentStateChangeDoesNotOverwrite(t)
				TestChatWorkflowDeletedRequestDoesNotApply(t)
				TestChatWorkflowSummaryPublicationRoutesBeforeArchive(t)
				TestChatWorkflowApplicationChangeDoesNotSearchArchive(t)
				return
			}
			if tc.Kind == "workflow_prompt_object_action_rules" {
				TestWorkflowPromptDiscoversObjectActionRules(t)
				TestWorkflowActionAppearanceAndUnavailableRules(t)
				TestWorkflowMeetingSummaryButtonUsesGenericProcess(t)
				return
			}
			if tc.Kind == "workflow_prompt_undeclared_output" {
				TestWorkflowPromptOutputRepair(t)
				TestWorkflowPromptOutputRepairBounded(t)
				TestWorkflowPromptOutputNormalize(t)
				return
			}
			if tc.Kind == "workflow_prompt_chat_discovery" {
				TestWorkflowPromptChatSourcesAndStreaming(t)
				TestWorkflowPromptChatCancellation(t)
				TestWorkflowPromptPartialSummary(t)
				return
			}
			if tc.Kind == "workflow_user_process_deletion" {
				TestWorkflowDeleteUserProcessAndProtectBase(t)
				return
			}
			if tc.Kind == "object_fallback_package_process" {
				TestWorkflowFallbackOnlyForUnsubscribedObjectsAndNoTaskRecursion(t)
				TestWorkflowMRProcessInstalledWithPackageAndFallbackAfterRemoval(t)
				return
			}
			if tc.Kind == "llm_wake_timeout" {
				TestLLMIdleTimeoutAfterSleep(t)
				TestLLMWakeTimeoutReleasesProviderSlot(t)
				TestLLMGenerationUsesInactivityTimeout(t)
				TestLLMIdleTimeoutPreservesParentCancellation(t)
				return
			}
			if tc.Kind == "chat_preview_context_memory" {
				TestOfficePreviewDoesNotRequireFinalFilename(t)
				TestChatContextIdenticalSaveDoesNotAdvanceRevision(t)
				TestChatPreviewRendersRequestedPageAndDoesNotAssembleAutomatically(t)
				TestChatContextPartialUpdatesScopeAndStaleVersion(t)
				TestChatContextIndexRemainsBoundedAndKeepsLargeDraftReference(t)
				TestChatLLMChoosesPreviewThenFinalToolFromConversation(t)
				return
			}
			if tc.Kind == "llm_stream_idle_timeout" {
				TestLLMGenerationUsesInactivityTimeout(t)
				TestLLMIdleTimeoutPreservesParentCancellation(t)
				t.Run("watchdog_publication", TestLLMIdleTimeoutPublishesWatchdogTimerSafely)
				return
			}
			if tc.Kind == "llm_context_limit_status" {
				TestLLMContextLimitOutcome(t)
				return
			}
			if tc.Kind == "chat_batch_message_sources" {
				t.Run("providers", TestConversationBatchesKeepSendersAndAllTaskAssignmentSources)
				t.Run("sender", TestConversationSenderUsesSourceIdentityWithoutMergingNamesakes)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=chat action sources|shared plugin SDK", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"), filepath.Join("..", "..", "..", "platforms", "web", "tests", "plugin-chat-batch.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("chat batch source UI/SDK regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "chat_reaction_created_task" {
				TestConversationTaskProofRejectsReactionsForeignPromisesAndInventedEvidence(t)
				TestConversationTaskReviewRejectsReactionButKeepsPoliteRequest(t)
				return
			}
			if tc.Kind == "chat_conversation_backfill" {
				t.Run("backfill", TestChatHistoryBackfillIsOneWholeConversationBeforeLiveArrivals)
				t.Run("arrival", TestNewChatMessageDuringSummaryRemainsPendingForNextWholePass)
				t.Run("event_api", TestRawAPIChatMessageGetsConversationWithoutIndividualWorkflow)
				t.Run("evidence", TestWholeChatSummaryTasksKeepVerifiedSourceAndFilters)
				t.Run("migration", TestWholeChatMigrationRetiresOldGraphsWithoutChangingTasksOrMail)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=chat conversation displays", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("whole chat summary UI regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "ai_chat_priority" {
				t.Run("admission", TestChatLLMPriorityAcrossProcessesAndDocumentStages)
				t.Run("dispatch", TestChatWorkflowPriorityAndPauseExemption)
				t.Run("stale", TestExpiredOrCancelledChatDoesNotBlockBackgroundLLM)
				return
			}
			if tc.Kind == "mts_personal_chat_titles" || tc.Kind == "personal_chat_surname_inflection" {
				t.Run("metadata", TestPluginConversationTitlesPreserveContentSourceAndAnalysis)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				args := []string{"--test", filepath.Join("..", "..", "..", "plugins", "mts_link", "chat.test.mjs")}
				if tc.Kind == "personal_chat_surname_inflection" {
					args = append(args, filepath.Join("..", "..", "..", "platforms", "web", "tests", "plugin-person-names.test.cjs"))
				}
				cmd := exec.CommandContext(ctx, "node", args...)
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("plugin conversation title regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "llm_queue_current_model" {
				t.Run("default", TestQueuedLLMUsesCurrentDefaultWithoutInterruptingRunningRequest)
				t.Run("pause", TestPausedLLMResolvesModelAfterResume)
				t.Run("assignment", TestQueuedLLMUsesCurrentAssignmentWithoutWaitingForRemovedConnection)
				t.Run("cancel", TestQueuedLLMCancellationLeavesNoModelOrSlot)
				return
			}
			if tc.Kind == "chat_context_repeated_participants" {
				t.Run("participants", TestConversationContextPreservesParticipantsWithoutRepeatedEnvelope)
				t.Run("splitting", TestConversationContextOverflowSplitsAndResolvesAcrossMessages)
				return
			}
			if tc.Kind == "llm_document_context_overflow" {
				t.Run("boundary", TestDocumentOverflowCrossBoundaryDecision)
				t.Run("overlap", TestDocumentOverflowOverlapAtBoundary)
				t.Run("references", TestDocumentOverflowPreservesDomainReferences)
				t.Run("attachments", TestDocumentSourcesIncludesAttachmentsAndPreservesMetadata)
				t.Run("capacity", TestDocumentFactsAtCapacityAreSplit)
				t.Run("guards", TestDocumentOverflowEvidenceAndCoverageGuards)
				t.Run("hierarchy", TestDocumentOverflowHierarchicalNotes)
				t.Run("checkpoint", TestDocumentOverflowProviderAndCheckpoint)
				return
			}
			if tc.Kind == "llm_provider_context_refusal" {
				TestProviderContextErrorEnvelopes(t)
				TestProviderContextRefusalRecoversWholeDocument(t)
				TestProviderNonContextRefusalsNeverSplit(t)
				return
			}
			if tc.Kind == "llm_provider_queues" {
				TestProviderQueuesDoNotBlockOtherProviders(t)
				TestQueuedLLMUsesCurrentDefaultWithoutInterruptingRunningRequest(t)
				TestChatLLMPriorityAcrossProcessesAndDocumentStages(t)
				return
			}
			if tc.Kind == "llm_context_budget" {
				TestLLMAutoContextLongMessage(t)
				return
			}
			if tc.Kind == "workflow_plugin_instructions" {
				TestWorkflowPluginInstructionsRequiredOnPackageInstall(t)
				TestWorkflowPluginInstructionsReachActualEditorModel(t)
				return
			}
			if tc.Kind == "calendar_import_fallback_tasks" {
				TestCalendarImportDoesNotCreateFallbackTask(t)
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=automatic task without a message", filepath.Join("..", "..", "..", "platforms", "web", "tests", "ui.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("calendar task provenance UI regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "identity_settings_save" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=identity save preserves local LLM", filepath.Join("..", "..", "..", "platforms", "web", "tests", "admin.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("identity settings UI regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "person_directory_resolution_details" {
				ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=person observations explain", filepath.Join("..", "..", "..", "platforms", "web", "tests", "persons.test.cjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("person resolution details UI regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "person_directory_shared_mailbox" {
				TestPersonDirectorySharedMailboxDoesNotIdentifyAuthors(t)
				return
			}
			if tc.Kind == "person_directory" {
				TestPersonDirectoryCrossSourceAndAmbiguity(t)
				TestPersonDirectoryBackfillAndTranscriptChecks(t)
				TestPersonDirectoryTranscriptChecksReachSummaryModel(t)
				return
			}
			if tc.Kind == "mts_chat_timestamp_recovery" {
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", filepath.Join("..", "..", "..", "plugins", "mts_link", "chat.test.mjs"))
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("MTS chat timestamp regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "mts_chat_common_selection" {
				TestMTSChatImportRequiresProject(t)
				return
			}
			if tc.Kind == "embedding_request_stale_after_restart" {
				TestLLMRecentLeaseSurvivesRestartAndSeparatesProcesses(t)
				return
			}
			if tc.Kind == "mts_personal_chats" {
				TestMTSPersonalChatsUseCommonSpaceAndRelationships(t)
				return
			}
			if tc.Kind == "source_configuration" {
				TestMTSLinkChatSelectionPreservesAuthorization(t)
				return
			}
			if tc.Kind == "llm_multi_model_status" {
				TestLLMStatusIncludesEveryConnection(t)
				return
			}
			if tc.Kind == "chat_selected_evidence" {
				TestReportedChatUsesFullSelectedMeetingDecision(t)
				return
			}
			if tc.Kind == "async_filter_settings" {
				TestAsyncFiltersPersistWithoutArchiveLocks(t)
				TestFilterReconciliationResumesBatchesAndNewestSettings(t)
				return
			}
			if tc.Kind == "excluded_mail_ingestion" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete excluded-mail regression case")
				}
				TestExcludedMailIsSkippedDuringImport(t)
				return
			}
			if tc.Kind == "shared_mail_context" {
				TestMessageAndFocusedAnalysisShareContext(t)
				return
			}
			if tc.Kind == "mail_memory_context" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete mail memory regression case")
				}
				TestMailAnalysisUsesCurrentScopedMemoryAtEveryStage(t)
				TestMailMemoryChangeInvalidatesCheckpointAndRemovalClearsInput(t)
				TestMailMemoryChangeDiscardsSavedDraft(t)
				TestMailMemoryBudgetPreservesProvenanceAndStoredContent(t)
				return
			}
			if tc.Kind == "rag_embedding_indexing" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete embedding indexing regression case")
				}
				TestRAGManagedLongDocumentAndPerInputDeadline(t)
				return
			}
			if tc.ID == "mts-chat-microsecond-timestamp" {
				TestDateFieldReportsOffendingValue(t)
				TestDateFieldAcceptsValidTimestamps(t)
				return
			}
			if tc.Kind == "pr_processing_recovery" {
				t.Run("manual_retry", TestFailedEventReanalyze)
				t.Run("sync_failure", TestFailedIncrementalSourceSyncDoesNotBlockQueuedMailAnalysis)
				t.Run("provider_privacy", TestLLMProviderErrorDoesNotExposeResponseData)
				t.Run("provider_retries", TestProviderRejectionStopsEventRetries)
				t.Run("folder_optin", TestFolderCodeOptInRoundTripAndRemoval)
				return
			}
			if tc.Kind == "source_scope_project_mapping" {
				t.Run("confluence", TestConfluenceMultipleScopesEnforceDocumentProjects)
				t.Run("jira", TestJiraProjectsMapTasksWithoutSourceProjectButton)
				t.Run("migration", TestLegacyConfluenceTrackingScopesPreserveProjects)
				return
			}
			if tc.Kind == "direct_source_connection" {
				t.Run("migration_and_removed_creation", TestLegacyConnectionsBecomeIndependentSources)
				return
			}
			if tc.Kind == "chat_plugin_package_connection" {
				TestChatCapabilitiesSeparatePackagesFromConnections(t)
				return
			}
			if tc.Kind == "plugin_role_monitoring" {
				t.Run("roles", TestPluginMonitoringSeparatesWorkflowAndSource)
				t.Run("source_count", TestAdminSourceCountMatchesVisibleSources)
				t.Run("authorization", TestSourceAuthorizationCheckDoesNotImportData)
				t.Run("poll_interval", TestPluginStatusUsesConfiguredPollingInterval)
				t.Run("on_demand", TestOnDemandSourceNeverExpiresFromInactivity)
				return
			}
			if tc.Kind == "knowledge_folder_scope" {
				TestKnowledgeDiagnosticsFindFolderAndExplainScope(t)
				return
			}
			if tc.Kind == "folder_knowledge_diagnostics" {
				TestKnowledgeDiagnosticsPreserveRejectedCardIgnoreAndChatGuidance(t)
				TestKnowledgeDiagnosticMissingSnapshotIsExplicit(t)
				return
			}
			if tc.Kind == "folder_source_monitoring" {
				TestFolderSourceMonitoringUsesScanAndIndex(t)
				return
			}
			if tc.Kind == "llm_assigned_model_unavailable" {
				TestAssignedModelErrorsNeverSwitchToAnotherConnection(t)
				return
			}
			if tc.Kind == "streamed_json_continuation" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete JSON continuation case")
				}
				TestStreamedJSONContinuationRecoversCompleteOrMalformedRestart(t)
				return
			}
			if tc.Kind == "message_analysis_timeout_resume" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete message timeout regression case")
				}
				TestDirectMessageAnalysisPreservesInputAndResumesDraft(t)
				return
			}
			if tc.Kind == "llm_unscoped_streaming" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete transport streaming regression case")
				}
				TestLLMStreamsWithoutProgressSubscriber(t)
				TestArchiveReferenceSelectionStreamsBeyondInactivityBudget(t)
				TestThreadStreamDraftSurvivesGatewayTimeoutAndWorkerRestart(t)
				return
			}
			if tc.Kind == "oldest_document_blocks_mail_queue" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete blocked mail queue regression case")
				}
				TestExhaustedOldestMailReleasesChronologicalQueue(t)
				return
			}
			if tc.Kind == "exchange_sync_resume" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete Exchange resume regression case")
				}
				runExchangeResumeCase(t)
				return
			}
			if tc.Kind == "newest_thread_queue" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete conversation ordering regression case")
				}
				t.Run("newest_thread", TestMailQueueNewestThreadsStartAtBeginning)
				t.Run("native_links", TestMailQueueNativeRepliesAndAmbiguousTitles)
				t.Run("unfinished_prefix", TestMailQueueAppendedReplyKeepsUnfinishedPrefixFirst)
				t.Run("independent_work", TestMailQueueActiveChainDoesNotBlockOtherThreads)
				t.Run("backfill_retry", TestInitialMailBackfillFailureKeepsAnalysisBlocked)
				t.Run("reply_order", TestMailQueueReplyOrderOverridesEqualOrSkewedTimestamps)
				t.Run("whole_chain_summary", TestMailTopicSummaryWaitsForWholeConversation)
				return
			}
			if tc.Kind == "chronological_mail_import" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" {
					t.Fatal("incomplete chronological mail regression case")
				}
				TestEventQueueWaitsForCompleteMailSyncBeforeNewestThreadAnalysis(t)
				return
			}
			if tc.Kind == "outgoing_reply_not_delegation" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" ||
					tc.PreviousEvent.Body == "" || tc.Event.Body == "" || tc.ExpectedTasks == nil ||
					tc.ExpectedNewDelegations == nil || tc.DirectAssignment == "" ||
					str(tc.IncorrectDelegation, "evidence") == "" {
					t.Fatal("incomplete outgoing reply regression case")
				}
				s := testServer(t)
				call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false, "settings": M{"initial_assignment_days": 30}}, 201)
				base := time.Now().UTC().Add(-2 * time.Hour)
				prior := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": tc.ID + "-prior", "event_type": "email", "direction": tc.PreviousEvent.Direction, "thread_external_id": tc.ID, "body": tc.PreviousEvent.Body, "occurred_at": base.Format(time.RFC3339)}, 202).(map[string]any)
				reply := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": tc.ID + "-reply", "event_type": "email", "direction": tc.Event.Direction, "thread_external_id": tc.ID, "body": tc.Event.Body, "participants": tc.Event.Participants, "occurred_at": base.Add(time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
				assignment := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": tc.ID + "-assignment", "event_type": "email", "direction": "OUTGOING", "thread_external_id": tc.ID, "body": tc.DirectAssignment, "occurred_at": base.Add(2 * time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
				policyJob(t, s, func(q *request) {
					q.createTask(M{"title": "Поделиться материалами направления А", "source_event_id": prior["id"], "status": "NEW"})
					candidate := copyMap(tc.IncorrectDelegation)
					candidate["delegation_id"] = ""
					candidate["is_new"] = true
					candidate["confidence"] = 0.99
					candidate["status"] = "ASSIGNED"
					q.applyDelegationAnalysis(reply, M{"items": []any{map[string]any(candidate)}}, nil, tc.Event.Body)
					if got := len(q.rows("SELECT id FROM tasks")); got != *tc.ExpectedTasks {
						t.Fatalf("created %d tasks, want %d", got, *tc.ExpectedTasks)
					}
					if got := len(q.rows("SELECT id FROM delegations")); got != *tc.ExpectedNewDelegations {
						t.Fatalf("created %d delegations, want %d", got, *tc.ExpectedNewDelegations)
					}
					candidate["evidence"] = tc.DirectAssignment
					q.applyDelegationAnalysis(assignment, M{"items": []any{map[string]any(candidate)}}, nil, tc.DirectAssignment)
					if got := len(q.rows("SELECT id FROM delegations")); got != *tc.ExpectedNewDelegations+1 {
						t.Fatalf("direct assignment created %d delegations, want %d", got, *tc.ExpectedNewDelegations+1)
					}
				})
				return
			}
			if tc.Kind == "jira_assignment_metadata_body" {
				ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, "node", "--test", "--test-name-pattern=Jira assignment metadata", "../../../plugins/jira/plugin.test.mjs")
				if output, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("Jira task metadata regression: %v\n%s", err, output)
				}
				return
			}
			if tc.Kind == "jira_assignment_status_filter" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" ||
					len(tc.AllowedStatuses) != 1 || tc.AllowedStatuses[0] != str(tc.JiraIssue, "allowed_status") ||
					str(tc.JiraIssue, "excluded_status") == tc.AllowedStatuses[0] ||
					str(tc.JiraIssue, "external_id") == "" || str(tc.JiraIssue, "title") == "" {
					t.Fatal("incomplete Jira assignment regression case")
				}
				s := testServer(t)
				created := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "jira_case", "label": "Fictional Jira", "permissions": []string{"tasks.write"}}, 201).(map[string]any)
				secret := str(created, "secret")
				task := M{"external_id": tc.JiraIssue["external_id"], "title": tc.JiraIssue["title"], "status": "NEW"}
				first := signedPluginPathCall(t, s, "jira_case", secret, "jira_case_nonce_0001", "tasks:batch",
					M{"mode": "assigned_snapshot", "tasks": []M{task}}, 200)
				id := first["items"].([]any)[0].(map[string]any)["task_id"]
				if first["created"] != float64(1) {
					t.Fatal("allowed Jira task was not created", first)
				}
				var analysisState string
				if err := s.Pool.QueryRow(context.Background(), "SELECT e.analysis_state FROM tasks t JOIN communication_events e ON e.id=t.source_event_id WHERE t.id=$1", id).Scan(&analysisState); err != nil || analysisState != "SKIPPED" {
					t.Fatal("imported Jira task was scheduled for message analysis", analysisState, err)
				}
				if _, err := s.Pool.Exec(context.Background(), "UPDATE tasks SET status='COMPLETED' WHERE id=$1", id); err != nil {
					t.Fatal(err)
				}
				same := signedPluginPathCall(t, s, "jira_case", secret, "jira_case_nonce_0002", "tasks:batch",
					M{"mode": "assigned_snapshot", "tasks": []M{task}}, 200)
				if same["items"].([]any)[0].(map[string]any)["status"] != "COMPLETED" {
					t.Fatal("unchanged Jira status reopened a completed task", same)
				}
				finished := copyMap(task)
				finished["status"] = "COMPLETED"
				gone := signedPluginPathCall(t, s, "jira_case", secret, "jira_case_nonce_0003", "tasks:batch",
					M{"mode": "assigned_delta", "tasks": []M{finished}}, 200)
				if gone["items"].([]any)[0].(map[string]any)["status"] != "COMPLETED" {
					t.Fatal("excluded Jira status kept a task active", gone)
				}
				back := signedPluginPathCall(t, s, "jira_case", secret, "jira_case_nonce_0004", "tasks:batch",
					M{"mode": "assigned_delta", "tasks": []M{task}}, 200)
				item := back["items"].([]any)[0].(map[string]any)
				if back["created"] != float64(0) || item["task_id"] != id || item["status"] != "NEW" {
					t.Fatal("returning Jira task was not reactivated in place", back)
				}
				missing := signedPluginPathCall(t, s, "jira_case", secret, "jira_case_nonce_0005", "tasks:batch",
					M{"mode": "assigned_snapshot", "tasks": []any{}, "close_missing": true, "active_external_ids": []any{}}, 200)
				if missing["closed_missing"] != float64(1) {
					t.Fatal("full Jira reconciliation missed a removed task", missing)
				}
				return
			}
			if tc.Kind == "jira_status_and_assignee_changed" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" ||
					str(tc.JiraIssue, "external_id") == "" || str(tc.JiraIssue, "title") == "" {
					t.Fatal("incomplete Jira status transition regression case")
				}
				s := testServer(t)
				created := call(t, s, "POST", "/api/v1/admin/plugins", M{"id": "jira_transition", "label": "Sample Jira", "permissions": []string{"tasks.write"}}, 201).(map[string]any)
				secret := str(created, "secret")
				initial := signedPluginPathCall(t, s, "jira_transition", secret, "jira_transition_nonce_0001", "tasks:batch",
					M{"mode": "assigned_snapshot", "tasks": []M{{"external_id": tc.JiraIssue["external_id"], "title": tc.JiraIssue["title"], "status": "NEW"}}}, 200)
				id := initial["items"].([]any)[0].(map[string]any)["task_id"]
				signedPluginPathCall(t, s, "jira_transition", secret, "jira_transition_nonce_0002", "tasks:batch",
					M{"mode": "assigned_snapshot", "tasks": []any{}, "close_missing": true, "active_external_ids": []any{}}, 200)
				var status string
				if err := s.Pool.QueryRow(context.Background(), "SELECT status FROM tasks WHERE id=$1", id).Scan(&status); err != nil || status != "COMPLETED" {
					t.Fatalf("missing Jira assignment remained active: %s %v", status, err)
				}
				return
			}
			if tc.Kind == "external_document_timeout_resume" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" ||
					tc.DocumentPrefix == "" || tc.DocumentTail == "" || tc.ExpectedFact == "" || tc.Repeat < 1 {
					t.Fatal("incomplete document timeout regression case")
				}
				content := strings.Repeat(tc.DocumentPrefix, tc.Repeat) + tc.DocumentTail
				checkExternalDocumentStreamResume(t, content, tc.ExpectedFact)
				return
			}
			if tc.Kind == "external_document_truncated" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" || tc.Subject == "" ||
					tc.DocumentPrefix == "" || tc.DocumentTail == "" || tc.Repeat < 1 || tc.ExpectedFact == "" {
					t.Fatal("incomplete external document regression case")
				}
				body := strings.Repeat(tc.DocumentPrefix, tc.Repeat) + tc.DocumentTail
				var received strings.Builder
				result := analyzeExternalDocumentWith(M{"title": tc.Subject, "url": "https://wiki.example.test/pages/42", "content": body}, 16384,
					func(_ string, input any, _, purpose string) M {
						value := input.(M)
						if purpose != "external_resource_analysis_result" {
							t.Fatal("intermediate document analysis")
						}
						received.WriteString(str(value, "content"))
						return M{"answer": tc.ExpectedFact}
					})
				if received.String() != body || !strings.Contains(result, tc.ExpectedFact) {
					t.Fatal("long document tail was omitted from primary analysis")
				}
				return
			}
			if tc.Kind == "delegation_short_name_transfer" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" || tc.Assignment == "" ||
					tc.Event.Body == "" || tc.Mention == "" || tc.CompletionReport == "" || tc.CompletionConfirmation == "" || str(tc.Assignee, "email") == "" ||
					str(tc.Candidate, "assignee_email") == "" || len(tc.Event.Participants) == 0 {
					t.Fatal("incomplete delegation transfer regression case")
				}
				s := testServer(t)
				call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false, "settings": M{"username": "me@example.test", "initial_assignment_days": 30}}, 201)
				base := time.Now().UTC().Add(-2 * time.Hour)
				assignment := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": tc.ID + "-assignment", "event_type": "email", "direction": "OUTGOING", "thread_external_id": tc.ID, "author": "me@example.test", "body": tc.Assignment, "occurred_at": base.Format(time.RFC3339)}, 202).(map[string]any)
				policyJob(t, s, func(q *request) {
					q.applyDelegationAnalysis(assignment, M{"items": []any{map[string]any(M{"delegation_id": "", "is_new": true, "title": "Донести приоритетность проверки отчётов", "assignee_name": tc.Assignee["name"], "assignee_email": tc.Assignee["email"], "evidence": tc.Assignment, "confidence": .99, "status": "ASSIGNED"})}}, nil, tc.Assignment)
				})
				items := call(t, s, "GET", "/api/v1/delegations", nil, 200).(map[string]any)["items"].([]any)
				if len(items) != 1 {
					t.Fatal("initial delegation missing", items)
				}
				id := str(items[0].(map[string]any), "id")
				mention := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": tc.ID + "-mention", "event_type": "email", "direction": "INCOMING", "thread_external_id": tc.ID, "author": tc.Assignee["email"], "participants": tc.Event.Participants, "body": tc.Mention, "occurred_at": base.Add(30 * time.Minute).Format(time.RFC3339)}, 202).(map[string]any)
				policyJob(t, s, func(q *request) {
					q.applyDelegationAnalysis(mention, M{"items": []any{map[string]any(M{"delegation_id": id, "is_new": false, "reassigned": false, "assignee_name": tc.Candidate["assignee_name"], "assignee_email": tc.Candidate["assignee_email"], "evidence": tc.Mention, "confidence": .99, "status": "ASSIGNED"})}}, q.rows("SELECT * FROM delegations"), tc.Mention)
				})
				if current := call(t, s, "GET", "/api/v1/delegations/"+id, nil, 200).(map[string]any); current["assignee_email"] != tc.Assignee["email"] {
					t.Fatal("mere mention changed the assignee", current)
				}
				reply := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": tc.ID + "-reply", "event_type": "email", "direction": "INCOMING", "thread_external_id": tc.ID, "author": tc.Assignee["email"], "participants": tc.Event.Participants, "body": tc.Event.Body, "occurred_at": base.Add(time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
				policyJob(t, s, func(q *request) {
					q.applyDelegationAnalysis(reply, M{"items": []any{map[string]any(M{"delegation_id": id, "is_new": false, "reassigned": true, "assignee_name": tc.Candidate["assignee_name"], "assignee_email": tc.Candidate["assignee_email"], "evidence": tc.Event.Body, "confidence": .99, "status": "IN_PROGRESS"})}}, q.rows("SELECT * FROM delegations"), tc.Event.Body)
				})
				detail := call(t, s, "GET", "/api/v1/delegations/"+id, nil, 200).(map[string]any)
				if detail["assignee_email"] != tc.Candidate["assignee_email"] || detail["status"] != "IN_PROGRESS" || len(detail["history"].([]any)) != 2 {
					t.Fatal("explicit short-name transfer was not applied", detail)
				}
				ambiguous := copyMap(reply)
				ambiguous["participants"] = append(append([]M{}, tc.Event.Participants...), tc.AmbiguousParticipant)
				if delegationUniqueParticipantInEvidence(ambiguous, tc.Event.Body, str(tc.Candidate, "assignee_name"), str(tc.Candidate, "assignee_email")) {
					t.Fatal("ambiguous first name was treated as a transfer")
				}
				report := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": tc.ID + "-report", "event_type": "email", "direction": "INCOMING", "thread_external_id": tc.ID, "author": tc.Candidate["assignee_email"], "body": tc.CompletionReport, "occurred_at": base.Add(90 * time.Minute).Format(time.RFC3339)}, 202).(map[string]any)
				policyJob(t, s, func(q *request) {
					q.applyDelegationAnalysis(report, M{"items": []any{map[string]any(M{"delegation_id": id, "is_new": false, "reassigned": false, "evidence": tc.CompletionReport, "confidence": .99, "status": "IN_REVIEW"})}}, q.rows("SELECT * FROM delegations"), tc.CompletionReport)
				})
				if current := call(t, s, "GET", "/api/v1/delegations/"+id, nil, 200).(map[string]any); current["status"] != "IN_REVIEW" {
					t.Fatal("employee completion bypassed user review", current)
				}
				confirmation := call(t, s, "POST", "/api/v1/events", M{"source_id": "mail", "source_type": "imap", "external_id": tc.ID + "-confirmation", "event_type": "email", "direction": "OUTGOING", "thread_external_id": tc.ID, "author": "me@example.test", "body": tc.CompletionConfirmation, "occurred_at": base.Add(2 * time.Hour).Format(time.RFC3339)}, 202).(map[string]any)
				policyJob(t, s, func(q *request) {
					q.applyDelegationAnalysis(confirmation, M{"items": []any{map[string]any(M{"delegation_id": id, "is_new": false, "reassigned": false, "evidence": tc.CompletionConfirmation, "confidence": .99, "status": "COMPLETED"})}}, q.rows("SELECT * FROM delegations"), tc.CompletionConfirmation)
				})
				if current := call(t, s, "GET", "/api/v1/delegations/"+id, nil, 200).(map[string]any); current["status"] != "COMPLETED" {
					t.Fatal("user confirmation did not complete the delegation", current)
				}
				return
			}
			if tc.Kind == "calendar_invitation_occurrence_list_duplicate" {
				TestCalendarInvitationAliasesRequireVerifiedOccurrence(t)
				TestCalendarInvitationDuplicatesAcrossListsAndResultLinks(t)
				return
			}
			if tc.Kind == "recurring_calendar_duplicate" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" || tc.Subject == "" || tc.SeriesUID == "" {
					t.Fatal("incomplete recurring calendar regression case")
				}
				base := M{"id": "series", "source_id": "mail", "external_uid": tc.SeriesUID, "title": tc.Subject, "starts_at": "2026-09-25T12:00:00Z", "ends_at": "2026-09-25T13:00:00Z", "mts_link_keys": []string{"id:meeting-room"}}
				occurrence := copyMap(base)
				occurrence["id"] = "occurrence"
				occurrence["external_uid"] = tc.SeriesUID + "::2026-09-25T12:00:00Z"
				occurrence["raw_headers"] = M{"Calendar-Event": M{"uid": occurrence["external_uid"], "series_uid": tc.SeriesUID, "calendar_view": true}}
				if got := uniqueTranscriptCalendar([]M{base, occurrence}); got != "occurrence" {
					t.Fatalf("calendar occurrence not selected: %v", got)
				}
				unrelated := copyMap(occurrence)
				unrelated["id"] = "different-series"
				unrelated["external_uid"] = "different-series::2026-09-25T12:00:00Z"
				unrelated["raw_headers"] = M{"Calendar-Event": M{"uid": unrelated["external_uid"], "series_uid": "different-series", "calendar_view": true}}
				if got := uniqueTranscriptCalendar([]M{base, unrelated}); got != nil {
					t.Fatalf("distinct meetings were merged: %v", got)
				}
				return
			}
			if tc.Kind == "mts_multiple_meeting_ids" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" || tc.LocationURL == "" || tc.BodyURL == "" || tc.TranscriptURL == "" {
					t.Fatal("incomplete MTS multi-ID regression case")
				}
				meeting := M{"location": tc.LocationURL, "body": tc.BodyURL, "title": tc.Subject, "starts_at": "2026-09-25T10:00:00Z", "ends_at": "2026-09-25T11:00:00Z", "status": "CONFIRMED"}
				meeting["mts_link_keys"] = calendarReferenceKeys(meeting)
				for _, link := range []string{tc.LocationURL, tc.BodyURL} {
					if !keysOverlap(meeting["mts_link_keys"], mtsKeys([]string{link})) {
						t.Fatalf("calendar ID from %s was lost", link)
					}
				}
				result := M{"title": "Fwd: Re: " + tc.Subject, "starts_at": "2026-09-25T10:59:00Z", "ends_at": "2026-09-25T11:15:00Z", "mts_link_keys": mtsKeys([]string{tc.TranscriptURL})}
				if overlap := transcriptOverlap(result, meeting); overlap <= 0 || meetingTitle(str(result, "title")) != meetingTitle(str(meeting, "title")) {
					t.Fatalf("short overlap and forwarded subject were not matched: %v", overlap)
				}
				return
			}
			if tc.Kind == "meeting_link_search" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" || tc.Subject == "" || tc.SearchQuery == "" {
					t.Fatal("incomplete meeting link search regression case")
				}
				s := testServer(t)
				call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "exchange", "enabled": false}, 201)
				start := time.Now().UTC().Add(72 * time.Hour)
				if tc.DaysAgo > 0 {
					start = time.Now().UTC().AddDate(0, 0, -tc.DaysAgo)
				}
				_, err := s.job(t.Context(), func(q *request) bool {
					event := q.createEvent(M{"source_id": "mail", "source_type": "exchange", "external_id": tc.ID, "event_type": "meeting_invitation", "body": tc.Subject, "occurred_at": start, "content_hash": tc.ID})
					q.insert("meetings", M{"source_id": "mail", "source_event_id": event["id"], "external_uid": tc.ID, "last_event_at": start, "title": tc.Subject, "starts_at": start, "ends_at": start.Add(time.Hour), "organizer": M{"name": "Сотрудник Примеров", "address": "colleague@example.test"}})
					return true
				})
				if err != nil {
					t.Fatal(err)
				}
				listed := call(t, s, "GET", "/api/v1/meetings?scope=all&q="+url.QueryEscape(tc.SearchQuery), nil, 200).(map[string]any)["items"].([]any)
				if len(listed) != 1 {
					t.Fatalf("future calendar meeting missing from partial link search: %v", listed)
				}
				return
			}
			if tc.Kind == "calendar_response" {
				if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" || tc.Subject == "" {
					t.Fatal("incomplete calendar response regression case")
				}
				s := testServer(t)
				source := call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201).(map[string]any)
				raw := "From: Example <example@example.test>\r\nTo: me@example.test\r\nSubject: " + tc.Subject + "\r\nMessage-ID: <calendar-response@example.test>\r\nDate: Thu, 1 Oct 2026 10:00:00 +0300\r\nContent-Type: text/calendar; method=REPLY; charset=utf-8\r\n\r\nBEGIN:VCALENDAR\r\nMETHOD:REPLY\r\nBEGIN:VEVENT\r\nUID:example-event\r\nDTSTART:20261001T080000Z\r\nPARTSTAT:ACCEPTED\r\nEND:VEVENT\r\nEND:VCALENDAR\r\n"
				parsed, err := parseMail([]byte(raw), tc.ID)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := s.job(t.Context(), func(q *request) bool { return q.persistMail(source, "OUTGOING", parsed) }); err != nil {
					t.Fatal(err)
				}
				if list := call(t, s, "GET", "/api/v1/threads", nil, 200).(map[string]any)["items"].([]any); len(list) != 0 {
					t.Fatalf("calendar response appeared in conversations: %v", list)
				}
				var state string
				if err := s.Pool.QueryRow(t.Context(), "SELECT analysis_state FROM communication_events WHERE external_id='<calendar-response@example.test>'").Scan(&state); err != nil || state != "IGNORED" {
					t.Fatalf("calendar response was queued for analysis: %s %v", state, err)
				}
				return
			}
			if tc.ID == "" || tc.ReportedBehavior == "" || tc.ExpectedBehavior == "" || tc.Event.Body == "" || len(tc.UserIdentity.Addresses) == 0 || tc.ExpectedTasks == nil {
				t.Fatal("incomplete regression case")
			}
			s := testServer(t)
			call(t, s, "POST", "/api/v1/admin/sources", M{"id": "mail", "label": "Mail", "source_type": "imap", "enabled": false}, 201)
			policyJob(t, s, func(q *request) {
				event := q.createEvent(M{
					"source_id": "mail", "source_type": "imap", "external_id": tc.ID,
					"event_type": "email", "direction": tc.Event.Direction,
					"body": tc.Event.Body, "participants": tc.Event.Participants,
					"occurred_at": time.Now().UTC(), "content_hash": tc.ID,
				})
				candidate := tc.Candidate
				candidate["priority"] = "NORMAL"
				candidate["confidence"] = 0.99
				q.taskCandidate(event, candidate, M{"eligible": true}, tc.UserIdentity.Addresses, tc.UserIdentity.Names, obj(q.settings(), "llm"))
				if got := len(q.rows("SELECT id FROM tasks")); got != *tc.ExpectedTasks {
					t.Fatalf("created %d tasks, want %d: %s", got, *tc.ExpectedTasks, tc.ExpectedBehavior)
				}
			})
		})
	}
}
