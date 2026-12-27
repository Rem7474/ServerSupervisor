package config

import (
	"fmt"
	"os"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// --init, agent.yaml.example and the wiki page describe one configuration.

func TestExampleFileIsTheOutputOfInit(t *testing.T) {
	example, err := os.ReadFile("../../agent.yaml.example")
	if err != nil {
		t.Fatal(err)
	}
	if string(example) != DefaultConfigFile() {
		t.Error("agent.yaml.example differs: cd agent && go run ./cmd/agent --init --config - > agent.yaml.example")
	}
}

func TestInitWritesEveryKeyWithItsDefault(t *testing.T) {
	var present map[string]any
	if err := yaml.Unmarshal([]byte(DefaultConfigFile()), &present); err != nil {
		t.Fatal(err)
	}
	for _, key := range Keys() {
		if _, ok := present[key]; !ok {
			t.Errorf("--init does not write %s", key)
		}
	}

	var got Config
	if err := yaml.Unmarshal([]byte(DefaultConfigFile()), &got); err != nil {
		t.Fatal(err)
	}
	want := defaultConfig()
	want.ServerURL, want.APIKey = exampleServerURL, exampleAPIKey
	for i := range reflect.TypeOf(got).NumField() {
		key := reflect.TypeOf(got).Field(i).Tag.Get("yaml")
		g, w := reflect.ValueOf(got).Field(i), reflect.ValueOf(*want).Field(i)
		if g.Kind() == reflect.Slice && g.Len() == 0 && w.Len() == 0 {
			continue
		}
		if !reflect.DeepEqual(g.Interface(), w.Interface()) {
			t.Errorf("--init writes %s: %v, the default is %v", key, g.Interface(), w.Interface())
		}
	}
}

// Rows of the option tables: | `key` | `default` | …
var optionRow = regexp.MustCompile("(?m)^\\| `([a-z0-9_]+)` \\| ([^|]+) \\|")

func TestWikiListsEveryKeyWithItsDefault(t *testing.T) {
	page, err := os.ReadFile("../../../wiki/Agent.md")
	if err != nil {
		t.Fatal(err)
	}
	documented := map[string]string{}
	for _, m := range optionRow.FindAllStringSubmatch(string(page), -1) {
		documented[m[1]] = strings.TrimSpace(m[2])
	}

	def := reflect.ValueOf(*defaultConfig())
	for i := range def.NumField() {
		key := def.Type().Field(i).Tag.Get("yaml")
		if key == "-" {
			continue
		}
		v := def.Field(i)
		var want string
		switch {
		case v.Kind() == reflect.String && v.String() == "", v.Kind() == reflect.Slice && v.Len() == 0:
			want = "vide"
		case v.Kind() == reflect.Slice:
			want = "quatre chemins Nginx, Apache, httpd et NPM"
		default:
			want = fmt.Sprintf("`%v`", v.Interface())
		}
		if got, ok := documented[key]; !ok {
			t.Errorf("wiki/Agent.md has no row for %s", key)
		} else if got != want {
			t.Errorf("wiki/Agent.md gives %s the default %s, it is %s", key, got, want)
		}
		delete(documented, key)
	}
	for key := range documented {
		t.Errorf("wiki/Agent.md documents %s, which the agent does not read", key)
	}
}
