package main

import (
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

var filterKeys = []string{"course", "section", "sem", "ext"}

func filterValues(f file, key string) []string {
	switch key {
	case "course":
		return f.Course.Codes
	case "section":
		return []string{strings.Join(strings.Fields(f.Section), "-")}
	case "sem":
		if f.Semester > 0 {
			return []string{strconv.Itoa(f.Semester)}
		}
	case "ext":
		return []string{strings.TrimPrefix(strings.ToLower(filepath.Ext(f.Name)), ".")}
	}
	return nil
}

type searchFilter struct{ key, value string }

func (s searchFilter) matches(f file) bool {
	for _, v := range filterValues(f, s.key) {
		v = strings.ToLower(v)
		if v != "" && (v == s.value || s.key == "section" && strings.HasPrefix(v, s.value)) {
			return true
		}
	}
	return false
}

func filterCompletions(query string, files []file) []string {
	i := strings.LastIndexAny(query, " \t") + 1
	head, token := query[:i], strings.ToLower(query[i:])
	options := make(map[string]bool)
	key, value, hasValue := strings.Cut(token, ":")
	if !hasValue {
		for _, k := range filterKeys {
			if strings.HasPrefix(k, token) {
				options[head+k+":"] = true
			}
		}
	} else if slices.Contains(filterKeys, key) {
		for _, f := range files {
			for _, v := range filterValues(f, key) {
				if v != "" && strings.HasPrefix(strings.ToLower(v), value) {
					options[head+key+":"+v] = true
				}
			}
		}
	}
	return slices.Sorted(maps.Keys(options))
}
