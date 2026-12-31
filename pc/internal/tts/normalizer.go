package tts

import (
	"regexp"
	"strconv"
	"strings"
)

var (
	vnDigits = []string{"không", "một", "hai", "ba", "bốn", "năm", "sáu", "bảy", "tám", "chín"}
	vnScales = []string{"", "nghìn", "triệu", "tỷ", "nghìn tỷ"}

	reZeroWidth      = regexp.MustCompile("[\u200B-\u200D\uFEFF\u00AD]")
	reDecorativeLine = regexp.MustCompile(`[*=_~•◆◇■□★☆●○─━═\-]{3,}`)
	reURL            = regexp.MustCompile(`(?i)https?://\S+|www\.\S+`)
	reMultiSpace     = regexp.MustCompile(`[ \t\x0B\f\r]+`)
	reMultiNewline   = regexp.MustCompile(`\n{2,}`)

	reFullDate     = regexp.MustCompile(`\b(\d{1,2})[/-](\d{1,2})[/-](\d{4})\b`)
	reShortDate    = regexp.MustCompile(`\b(\d{1,2})/(\d{1,2})\b`)
	reTime         = regexp.MustCompile(`\b(\d{1,2})[:hH](\d{2})\b`)
	reTempC        = regexp.MustCompile(`(\d+(?:[.,]\d+)?)\s*°\s*[cC]\b`)
	rePercent      = regexp.MustCompile(`(\d+(?:[.,]\d+)?)\s*%`)
	reRomanHeader  = regexp.MustCompile(`(?i)\b(chương|hồi|quyển|phần|tập|mục|thế kỷ|đời|loại|cấp)\s+([IVXLCDM]{1,7})\b`)
	reCurrencyVND  = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)*)\s*(vnđ|vnd|đ)(?:\b|[^\p{L}]|$)`)
	reCurrencyUSD  = regexp.MustCompile(`(?i)\$\s*(\d+(?:[.,]\d+)?)|(\d+(?:[.,]\d+)?)\s*usd\b`)
	reUnit         = regexp.MustCompile(`(?i)(\d+(?:[.,]\d+)?)\s*(km|cm|mm|kg|mg|ml|gb|mb|kb|m|g|l)\b`)
	reThousandDot  = regexp.MustCompile(`\b(\d{1,3}(?:\.\d{3})+)\b`)
	reDecimalComma = regexp.MustCompile(`\b(\d+),(\d+)\b`)
	reInteger      = regexp.MustCompile(`\b(\d{1,12})\b`)

	vnAbbrevs = []struct {
		re   *regexp.Regexp
		repl string
	}{
		{regexp.MustCompile(`(?i)\bTP\.`), "Thành phố "},
		{regexp.MustCompile(`(?i)\bPGS\.`), "Phó giáo sư "},
		{regexp.MustCompile(`(?i)\bGS\.`), "Giáo sư "},
		{regexp.MustCompile(`(?i)\bTS\.`), "Tiến sĩ "},
		{regexp.MustCompile(`(?i)\bThS\.`), "Thạc sĩ "},
		{regexp.MustCompile(`(?i)\bv\.v\.`), "vân vân"},
		{regexp.MustCompile(`(?i)\bVD:`), "Ví dụ:"},
		{regexp.MustCompile(`(?i)\bSTT\b`), "số thứ tự"},
	}
)

// NormalizeVietnameseForTTS prepares Vietnamese book prose for offline Piper VITS synthesis.
// Ported from VietRead TTS (tinyAsr) VietnameseTextNormalizer.
func NormalizeVietnameseForTTS(raw string, forOfflinePiper bool) string {
	text := sanitizeTTSText(raw)
	if text == "" {
		return ""
	}
	text = reZeroWidth.ReplaceAllString(text, "")
	text = reURL.ReplaceAllString(text, " ")
	text = reDecorativeLine.ReplaceAllString(text, ". ")

	replacer := strings.NewReplacer(
		"“", `"`,
		"”", `"`,
		"‘", "'",
		"’", "'",
		"…", "...",
		"—", ", ",
		"–", ", ",
	)
	text = replacer.Replace(text)

	if forOfflinePiper {
		text = expandVietnameseForPiper(text)
	}

	text = reMultiSpace.ReplaceAllString(text, " ")
	text = reMultiNewline.ReplaceAllString(text, "\n")
	return strings.TrimSpace(text)
}

func expandVietnameseForPiper(text string) string {
	for _, a := range vnAbbrevs {
		text = a.re.ReplaceAllString(text, a.repl)
	}

	// Chương IV -> Chương bốn
	text = reRomanHeader.ReplaceAllStringFunc(text, func(match string) string {
		sub := reRomanHeader.FindStringSubmatch(match)
		if len(sub) < 3 {
			return match
		}
		if num, ok := romanToInt(sub[2]); ok {
			return sub[1] + " " + vnIntegerToWords(int64(num))
		}
		return match
	})

	// 12/05/2026
	text = reFullDate.ReplaceAllStringFunc(text, func(match string) string {
		sub := reFullDate.FindStringSubmatch(match)
		d, err1 := strconv.Atoi(sub[1])
		mo, err2 := strconv.Atoi(sub[2])
		y, err3 := strconv.Atoi(sub[3])
		if err1 == nil && err2 == nil && err3 == nil && d >= 1 && d <= 31 && mo >= 1 && mo <= 12 {
			return "ngày " + vnIntegerToWords(int64(d)) +
				" tháng " + vnIntegerToWords(int64(mo)) +
				" năm " + vnIntegerToWords(int64(y))
		}
		return match
	})

	// 12/05
	text = reShortDate.ReplaceAllStringFunc(text, func(match string) string {
		sub := reShortDate.FindStringSubmatch(match)
		d, err1 := strconv.Atoi(sub[1])
		mo, err2 := strconv.Atoi(sub[2])
		if err1 == nil && err2 == nil && d >= 1 && d <= 31 && mo >= 1 && mo <= 12 {
			return "ngày " + vnIntegerToWords(int64(d)) + " tháng " + vnIntegerToWords(int64(mo))
		}
		return match
	})

	// 14:30, 8h00
	text = reTime.ReplaceAllStringFunc(text, func(match string) string {
		sub := reTime.FindStringSubmatch(match)
		h, err1 := strconv.Atoi(sub[1])
		min, err2 := strconv.Atoi(sub[2])
		if err1 == nil && err2 == nil && h >= 0 && h <= 23 && min >= 0 && min <= 59 {
			hw := vnIntegerToWords(int64(h))
			if min == 0 {
				return hw + " giờ"
			}
			return hw + " giờ " + vnIntegerToWords(int64(min)) + " phút"
		}
		return match
	})

	// 37°C
	text = reTempC.ReplaceAllStringFunc(text, func(match string) string {
		sub := reTempC.FindStringSubmatch(match)
		return expandRawVNNumber(sub[1]) + " độ xê"
	})

	// 50%
	text = rePercent.ReplaceAllStringFunc(text, func(match string) string {
		sub := rePercent.FindStringSubmatch(match)
		return expandRawVNNumber(sub[1]) + " phần trăm"
	})

	// Tiền tệ
	text = reCurrencyVND.ReplaceAllStringFunc(text, func(match string) string {
		sub := reCurrencyVND.FindStringSubmatch(match)
		tail := match[len(sub[0]):]
		// Preserve trailing non-letter punctuation (e.g. closing paren)
		last := sub[0][len(sub[0])-1]
		if last != 'd' && last != 'D' && !strings.HasSuffix(strings.ToLower(sub[0]), "đ") {
			tail = string(last) + tail
		}
		return expandRawVNNumber(sub[1]) + " đồng" + tail
	})
	text = reCurrencyUSD.ReplaceAllStringFunc(text, func(match string) string {
		sub := reCurrencyUSD.FindStringSubmatch(match)
		num := sub[1]
		if num == "" {
			num = sub[2]
		}
		return expandRawVNNumber(num) + " đô la"
	})

	// Đơn vị
	text = reUnit.ReplaceAllStringFunc(text, func(match string) string {
		sub := reUnit.FindStringSubmatch(match)
		num := expandRawVNNumber(sub[1])
		unit := strings.ToLower(sub[2])
		switch unit {
		case "km":
			unit = "ki lô mét"
		case "cm":
			unit = "xăng ti mét"
		case "mm":
			unit = "mi li mét"
		case "m":
			unit = "mét"
		case "kg":
			unit = "ki lô gam"
		case "mg":
			unit = "mi li gam"
		case "g":
			unit = "gam"
		case "ml":
			unit = "mi li lít"
		case "l":
			unit = "lít"
		case "gb":
			unit = "ghi ga bai"
		case "mb":
			unit = "mê ga bai"
		case "kb":
			unit = "ki lô bai"
		}
		return num + " " + unit
	})

	// 1.000.000
	text = reThousandDot.ReplaceAllStringFunc(text, func(match string) string {
		plain := strings.ReplaceAll(match, ".", "")
		if n, err := strconv.ParseInt(plain, 10, 64); err == nil {
			return vnIntegerToWords(n)
		}
		return match
	})

	// 3,5
	text = reDecimalComma.ReplaceAllStringFunc(text, func(match string) string {
		sub := reDecimalComma.FindStringSubmatch(match)
		return vnDecimalToWords(sub[1], sub[2])
	})

	// Số nguyên còn lại
	text = reInteger.ReplaceAllStringFunc(text, func(match string) string {
		if n, err := strconv.ParseInt(match, 10, 64); err == nil {
			return vnIntegerToWords(n)
		}
		return match
	})

	return text
}

func expandRawVNNumber(raw string) string {
	norm := strings.ReplaceAll(raw, ".", "")
	if idx := strings.IndexByte(norm, ','); idx >= 0 {
		return vnDecimalToWords(norm[:idx], norm[idx+1:])
	}
	if n, err := strconv.ParseInt(norm, 10, 64); err == nil {
		return vnIntegerToWords(n)
	}
	return raw
}

func vnIntegerToWords(value int64) string {
	if value == 0 {
		return "không"
	}
	if value < 0 {
		return "âm " + vnIntegerToWords(-value)
	}
	var groups []int
	for rem := value; rem > 0; rem /= 1000 {
		groups = append(groups, int(rem%1000))
	}
	var parts []string
	for i := len(groups) - 1; i >= 0; i-- {
		g := groups[i]
		if g == 0 {
			continue
		}
		isHighest := len(parts) == 0
		gt := vnReadThreeDigits(g, !isHighest)
		scale := ""
		if i < len(vnScales) {
			scale = vnScales[i]
		}
		if scale != "" {
			parts = append(parts, gt+" "+scale)
		} else {
			parts = append(parts, gt)
		}
	}
	return strings.TrimSpace(strings.Join(parts, " "))
}

func vnReadThreeDigits(number int, showZeroHundred bool) string {
	hundred := number / 100
	ten := (number % 100) / 10
	unit := number % 10

	var sb strings.Builder
	if hundred > 0 || showZeroHundred {
		sb.WriteString(vnDigits[hundred])
		sb.WriteString(" trăm")
	}
	if ten > 1 {
		if sb.Len() > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString(vnDigits[ten])
		sb.WriteString(" mươi")
		switch unit {
		case 1:
			sb.WriteString(" mốt")
		case 4:
			sb.WriteString(" tư")
		case 5:
			sb.WriteString(" lăm")
		case 2, 3, 6, 7, 8, 9:
			sb.WriteByte(' ')
			sb.WriteString(vnDigits[unit])
		}
	} else if ten == 1 {
		if sb.Len() > 0 {
			sb.WriteByte(' ')
		}
		sb.WriteString("mười")
		if unit == 5 {
			sb.WriteString(" lăm")
		} else if unit >= 1 {
			sb.WriteByte(' ')
			sb.WriteString(vnDigits[unit])
		}
	} else if unit > 0 {
		if sb.Len() > 0 {
			sb.WriteString(" linh ")
			sb.WriteString(vnDigits[unit])
		} else {
			sb.WriteString(vnDigits[unit])
		}
	}
	return sb.String()
}

func vnDecimalToWords(intPart, fracPart string) string {
	n, err := strconv.ParseInt(intPart, 10, 64)
	if err != nil {
		return intPart + " phẩy " + fracPart
	}
	intWords := vnIntegerToWords(n)
	var fracWords string
	if len(fracPart) <= 2 && !strings.HasPrefix(fracPart, "0") {
		if fn, err := strconv.ParseInt(fracPart, 10, 64); err == nil {
			fracWords = vnIntegerToWords(fn)
		}
	}
	if fracWords == "" {
		var ds []string
		for _, ch := range fracPart {
			if ch >= '0' && ch <= '9' {
				ds = append(ds, vnDigits[ch-'0'])
			} else {
				ds = append(ds, string(ch))
			}
		}
		fracWords = strings.Join(ds, " ")
	}
	return intWords + " phẩy " + fracWords
}

func romanToInt(roman string) (int, bool) {
	if roman == "" {
		return 0, false
	}
	upper := strings.ToUpper(roman)
	total := 0
	prev := 0
	for i := len(upper) - 1; i >= 0; i-- {
		var cur int
		switch upper[i] {
		case 'I':
			cur = 1
		case 'V':
			cur = 5
		case 'X':
			cur = 10
		case 'L':
			cur = 50
		case 'C':
			cur = 100
		case 'D':
			cur = 500
		case 'M':
			cur = 1000
		default:
			return 0, false
		}
		if cur < prev {
			total -= cur
		} else {
			total += cur
			prev = cur
		}
	}
	if total >= 1 && total <= 3999 {
		return total, true
	}
	return 0, false
}
