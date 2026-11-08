package translit

import "strings"

var toLatin = map[rune]string{
	'а': "a", 'б': "b", 'в': "v", 'г': "g", 'д': "d", 'е': "e", 'ё': "e",
	'ж': "zh", 'з': "z", 'и': "i", 'й': "i", 'к': "k", 'л': "l", 'м': "m",
	'н': "n", 'о': "o", 'п': "p", 'р': "r", 'с': "s", 'т': "t", 'у': "u",
	'ф': "f", 'х': "kh", 'ц': "ts", 'ч': "ch", 'ш': "sh", 'щ': "shch",
	'ъ': "", 'ы': "y", 'ь': "", 'э': "e", 'ю': "yu", 'я': "ya",
}

var toCyrillic = []struct {
	latin    string
	cyrillic string
}{
	{"shch", "щ"}, {"zh", "ж"}, {"kh", "х"}, {"ts", "ц"}, {"ch", "ч"},
	{"sh", "ш"}, {"yu", "ю"}, {"ya", "я"}, {"ph", "ф"},
	{"a", "а"}, {"b", "б"}, {"v", "в"}, {"g", "г"}, {"d", "д"}, {"e", "е"},
	{"z", "з"}, {"i", "и"}, {"k", "к"}, {"l", "л"}, {"m", "м"}, {"n", "н"},
	{"o", "о"}, {"p", "п"}, {"r", "р"}, {"s", "с"}, {"t", "т"}, {"u", "у"},
	{"f", "ф"}, {"c", "к"}, {"y", "ы"}, {"x", "кс"}, {"j", "й"}, {"h", "х"},
}

func Latin(value string) string {
	var builder strings.Builder
	for _, symbol := range strings.ToLower(value) {
		if mapped, ok := toLatin[symbol]; ok {
			builder.WriteString(mapped)
			continue
		}
		builder.WriteRune(symbol)
	}
	return builder.String()
}

func Cyrillic(value string) string {
	lower := strings.ToLower(value)
	var builder strings.Builder
	for index := 0; index < len(lower); {
		matched := false
		for _, entry := range toCyrillic {
			if strings.HasPrefix(lower[index:], entry.latin) {
				builder.WriteString(entry.cyrillic)
				index += len(entry.latin)
				matched = true
				break
			}
		}
		if !matched {
			builder.WriteByte(lower[index])
			index++
		}
	}
	return builder.String()
}

func HasCyrillic(value string) bool {
	for _, symbol := range value {
		if symbol >= 'а' && symbol <= 'я' {
			return true
		}
	}
	return false
}
