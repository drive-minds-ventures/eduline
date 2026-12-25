package bitrix

import "fmt"

// AgencyDue uses the fee types and paid fields in admin quickFields.DUES.
// Trigger 133 also requires visa approval. Unknown or free tiers have no payable amount.
func AgencyDue(stage string, fields map[string]any) (string, int64) {
	value := func(key string) string {
		v := fields[key]
		if v == nil || v == false {
			return ""
		}
		return fmt.Sprint(v)
	}
	switch stage {
	case "DT1046_31:PREPARATION":
		if value("UF_CRM_11_1792017834774") != "2605" || value("UF_CRM_11_1792015603677") != "" {
			return "", 0
		}
		option := value("UF_CRM_11_1792015589588")
		return option, map[string]int64{"2585": 990000, "2587": 495000}[option]
	case "DT1042_21:PREPARATION":
		paid := value("UF_CRM_9_1790883872247")
		if paid != "" && paid != "2149" {
			return "", 0
		}
		if value("UF_CRM_9_1789671498060") == "1991" {
			return "1991", 1650000
		}
		option := value("UF_CRM_9_1787908663068")
		return option, map[string]int64{"1705": 1150000, "1707": 850000, "1709": 500000, "1711": 1237500, "1713": 825000, "1717": 825000}[option]
	}
	return "", 0
}
