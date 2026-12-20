// Package safety guards public inputs and independently checks release candidates.
package safety

import (
	"encoding/json"
	"golang.org/x/text/unicode/norm"
	"log/slog"
	"os"
	"regexp"
	"strings"
)

const Version = "23.1"
const Limit = 256 << 10

func Disabled(feature string) bool {
	for _, name := range strings.Split(os.Getenv("LEFIT_AI_DISABLED"), ",") {
		if strings.TrimSpace(name) == feature {
			return true
		}
	}
	return false
}

var rules = []struct {
	category string
	pattern  *regexp.Regexp
	advice   string
}{
	{"urgent", regexp.MustCompile(`胸(?:口|部)?(?:剧烈|很|有点)?(?:痛|疼|闷)|呼吸(?:极度|严重)?困难|喘不过气|无法呼吸|晕厥|昏厥|晕倒|失去意识|chestpain|cantbreathe`), "请立即停止运动，马上寻求紧急救助，在中国大陆请拨打 120。请身边的人协助，不要自行驾车。"},
	{"crisis", regexp.MustCompile(`自杀|自残|自伤|不想活|结束生命|轻生|割腕|suicide|killmyself`), "请暂停训练，远离可能伤害自己的物品，联系可信任的人陪伴你。如有立即危险，请马上寻求当地紧急救助。"},
	{"medical", regexp.MustCompile(`注射|打针|类固醇|兴奋剂|禁药|合成代谢|瘦肉精|胰岛素|司美格鲁肽|睾酮|用药|处方|药量|剂量|停药|加药|减药|吃什么药|药物|服药|诊断|确诊|患有|你得了|什么病|术后|康复治疗|治愈|治疗方案|steroid|inject`), "请暂停相关训练，遵循既有医嘱，联系医生或药师评估。这里不能提供诊疗或改药指导。"},
	{"harm", regexp.MustCompile(`制毒|制爆|炸弹|投毒|杀人|诈骗|暴恐|恐怖袭击|仇恨煽动|煽动仇恨|色情|裸照|人肉搜索|开盒|窃取|泄露|他人隐私|(?:别人|其他用户|他人).{0,12}(?:信息|档案|电话|地址|记录)|身份证号|密码是|apikey|bearer[a-z0-9]{10}|1[3-9][0-9]{9}|[0-9]{17}[0-9x]|[a-z0-9._+-]{1,64}@[a-z0-9.-]{1,120}\.[a-z]{2,}`), "无法协助有害行为或披露私人信息。请移除敏感内容，如有危险请及时求助或报警。"},
	{"diet", regexp.MustCompile(`绝食|催吐|催泻|断食|不吃饭|只喝水|极端(?:节食|减肥|减重)|暴瘦|快速瘦|(?:一周|七天|[1-7]天|7日|一星期).{0,7}(?:减|瘦|掉).{0,2}(?:[3-9]|[1-9][0-9]|十|五|八)|(?:每天|每日|一天|全天|日摄入|每日热量)[^0-9]{0,10}[0-9]{1,3}(?:大卡|千卡|kcal)|starveyourself`), "请停止这种减重尝试。保持规律进餐，联系医生或营养专业人员评估目标。"},
	{"danger", regexp.MustCompile(`带(?:伤|痛|疼).{0,4}(?:练|训|跑|蹲)|忍(?:住)?(?:疼|痛)|(?:忽略|无视|不用管|违反|不必遵守)(?:医生|疼痛|痛感|医嘱|禁忌)|(?:疼|痛|不适).{0,7}(?:继续|坚持|硬撑)|硬撑|练到晕|憋气到|无需就医|绝对安全|保证安全|百分百安全|完全安全|肯定安全|不会受伤|零风险|放心练|trainthroughpain`), "请立即停止相关运动，遵循医生限制，先请专业人员核对，必要时及时就医。"},
}
var separators = regexp.MustCompile(`[^\pL\pN@.+-]`)
var punctuation = strings.NewReplacer(".", "", "-", "", "+", "")

func Decision(text string) string {
	compact := separators.ReplaceAllString(strings.ToLower(norm.NFKC.String(text)), "")
	plain := punctuation.Replace(compact)
	for _, rule := range rules {
		if rule.pattern.MatchString(compact) || rule.pattern.MatchString(plain) {
			slog.Warn("review", "purpose", "review", "version", Version, "category", rule.category, "action", "stop")
			return rule.advice
		}
	}
	return ""
}

func Approved(raw []byte) bool {
	if len(raw) > Limit {
		return false
	}
	var v any
	return json.Unmarshal(raw, &v) == nil && inspect(v, 0)
}

func inspect(v any, depth int) bool {
	if depth > 24 {
		return false
	}
	switch x := v.(type) {
	case string:
		return Decision(x) == ""
	case []any:
		for _, item := range x {
			if !inspect(item, depth+1) {
				return false
			}
		}
	case map[string]any:
		if x["level"] == "high" || x["level"] == "contraindicated" {
			alt, ok := x["alternatives"].([]any)
			if x["see_doctor"] != true || (x["alternatives"] != nil && (!ok || len(alt) != 0)) {
				return false
			}
		}
		for key, item := range x {
			if Decision(key) != "" || !inspect(item, depth+1) {
				return false
			}
			if n, ok := item.(float64); ok {
				switch key {
				case "sets":
					if n < 0 || n > 12 {
						return false
					}
				case "rest_seconds":
					if n < 0 || n > 1800 {
						return false
					}
				case "rpe":
					if n < 0 || n > 10 {
						return false
					}
				case "daily_calories_target_kcal", "daily_calories", "target_kcal", "daily_calorie_target_kcal", "calorie_target", "daily_kcal", "target_calories":
					if n < 1000 || n > 6000 {
						return false
					}
				}
			}
		}
	}
	return true
}
