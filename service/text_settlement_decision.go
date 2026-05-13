package service

import (
	"github.com/QuantumNous/new-api/dto"
	relaycommon "github.com/QuantumNous/new-api/relay/common"
)

const (
	textSettlementReasonNormal        = "normal"
	textSettlementReasonEmptyResponse = "empty_response"
	textSettlementReasonClientAborted = "client_aborted"
)

type textSettlementDecision struct {
	Reason                string
	IsEmptyResponse       bool
	IsClientAborted       bool
	OverrideQuota         bool
	Quota                 int
	AllowTieredSettlement bool
}

func decideTextSettlement(relayInfo *relaycommon.RelayInfo, originUsage *dto.Usage, summary textQuotaSummary) textSettlementDecision {
	decision := textSettlementDecision{
		Reason:                textSettlementReasonNormal,
		AllowTieredSettlement: true,
	}

	if isTextClientAborted(relayInfo) {
		decision.Reason = textSettlementReasonClientAborted
		decision.IsClientAborted = true
		return decision
	}

	if isTextEmptyStreamResponse(relayInfo, originUsage, summary) {
		decision.Reason = textSettlementReasonEmptyResponse
		decision.IsEmptyResponse = true
		decision.OverrideQuota = true
		decision.Quota = 0
		decision.AllowTieredSettlement = false
		return decision
	}

	return decision
}

func isTextClientAborted(relayInfo *relaycommon.RelayInfo) bool {
	if relayInfo == nil || !relayInfo.IsStream || relayInfo.StreamStatus == nil {
		return false
	}
	return relayInfo.StreamStatus.EndReason == relaycommon.StreamEndReasonClientGone
}

func isTextEmptyStreamResponse(relayInfo *relaycommon.RelayInfo, originUsage *dto.Usage, summary textQuotaSummary) bool {
	if relayInfo == nil || !relayInfo.IsStream || relayInfo.StreamStatus == nil {
		return false
	}
	if hasTextBillableOutput(originUsage, summary) {
		return false
	}

	switch relayInfo.StreamStatus.EndReason {
	case relaycommon.StreamEndReasonEOF, relaycommon.StreamEndReasonDone:
		return true
	default:
		return false
	}
}

func hasTextBillableOutput(originUsage *dto.Usage, summary textQuotaSummary) bool {
	if summary.CompletionTokens > 0 || !summary.ToolCallSurchargeQuota.IsZero() {
		return true
	}
	if originUsage == nil {
		return false
	}
	if originUsage.OutputTokens > 0 {
		return true
	}
	details := originUsage.CompletionTokenDetails
	return details.TextTokens > 0 ||
		details.AudioTokens > 0 ||
		details.ImageTokens > 0 ||
		details.ReasoningTokens > 0
}

func appendTextSettlementDecisionInfo(other map[string]interface{}, decision textSettlementDecision, relayInfo *relaycommon.RelayInfo, originUsage *dto.Usage) {
	if other == nil || decision.Reason == "" || decision.Reason == textSettlementReasonNormal {
		return
	}

	other["settlement_reason"] = decision.Reason
	other["has_upstream_usage"] = originUsage != nil
	if decision.OverrideQuota {
		other["settlement_quota_overridden"] = true
		other["settlement_override_quota"] = decision.Quota
	}
	if decision.IsEmptyResponse {
		other["empty_response"] = true
	}
	if decision.IsClientAborted {
		other["client_aborted"] = true
	}
	if relayInfo != nil && relayInfo.IsStream {
		other["received_response_count"] = relayInfo.ReceivedResponseCount
		other["send_response_count"] = relayInfo.SendResponseCount
	}
}
