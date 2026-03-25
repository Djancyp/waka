package syntaxhighlight

import (
	"strings"

	"github.com/go-enry/go-enry/v2"
)

// DetectLanguage detects the programming language from code
func DetectLanguage(code string) string {
	if code == "" {
		return "text"
	}

	language := enry.GetLanguage(code)
	if language == enry.OtherLanguage {
		return "text"
	}

	return strings.ToLower(language)
}

// DetectLanguageFromHint detects language with a hint/filename
func DetectLanguageFromHint(code, hint string) string {
	if hint != "" {
		// Try to get language from file extension or name
		language := enry.GetLanguageByAlias(hint)
		if language != enry.OtherLanguage {
			return strings.ToLower(language)
		}
	}

	return DetectLanguage(code)
}

// GetLanguageAliases returns common aliases for a language
func GetLanguageAliases(language string) []string {
	// Common language aliases mapping
	aliases := map[string][]string{
		"javascript": {"js", "jsx", "es6", "node"},
		"typescript": {"ts", "tsx"},
		"python": {"py", "python3", "python2"},
		"ruby": {"rb", "ruby", "jruby"},
		"php": {"php", "php3", "php4", "php5"},
		"java": {"java"},
		"go": {"go", "golang"},
		"rust": {"rs", "rust"},
		"c": {"c"},
		"cpp": {"cpp", "c++", "cxx"},
		"csharp": {"cs", "c#", "csharp"},
		"shell": {"sh", "bash", "zsh", "fish", "shell"},
		"html": {"html", "htm", "xhtml"},
		"css": {"css"},
		"json": {"json"},
		"yaml": {"yaml", "yml"},
		"markdown": {"md", "markdown", "mkd"},
		"sql": {"sql"},
		"xml": {"xml"},
	}

	if aliases, ok := aliases[strings.ToLower(language)]; ok {
		return aliases
	}
	return []string{language}
}
