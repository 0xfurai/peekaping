package kumaimport

import "cmp"

func pagerdutyChannel(k kumaChannel) map[string]any {
	resolve := k.text("pagerdutyAutoResolve")
	if resolve != "acknowledge" && resolve != "resolve" {
		resolve = "0"
	}
	return map[string]any{
		"pagerduty_integration_key": k.text("pagerdutyIntegrationKey"),
		"pagerduty_integration_url": cmp.Or(k.trimmed("pagerdutyIntegrationUrl"), "https://events.pagerduty.com/v2/enqueue"),
		"pagerduty_priority":        k.oneOf("pagerdutyPriority", "warning", "info", "warning", "error", "critical"),
		"pagerduty_auto_resolve":    resolve,
	}
}

func opsgenieChannel(k kumaChannel) map[string]any {
	region := "us"
	if k.text("opsgenieRegion") == "eu" {
		region = "eu"
	}
	// Kuma takes 3 for none
	priority := k.within("opsgeniePriority", cmp.Or(k.number("opsgeniePriority"), 3), 1, 5)
	return map[string]any{"region": region, "api_key": k.text("opsgenieApiKey"), "priority": priority}
}

func pagertreeChannel(k kumaChannel) map[string]any {
	return map[string]any{
		"integrationUrl": k.trimmed("pagertreeIntegrationUrl"),
		"urgency":        k.oneOf("pagertreeUrgency", "medium", "silent", "low", "medium", "high", "critical"),
		"autoResolve":    k.text("pagertreeAutoResolve") == "resolve", "authToken": "",
	}
}

func grafanaOncallChannel(k kumaChannel) map[string]any {
	return map[string]any{"grafana_oncall_url": k.trimmed("GrafanaOncallURL")}
}
