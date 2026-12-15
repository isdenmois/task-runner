package runner

import "testing"

func TestRewriteScriptBody(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{name: "empty", body: "", want: ""},
		{name: "plain command", body: "echo hello", want: "echo hello"},
		{name: "npm run", body: "npm run build", want: "r build"},
		{name: "npm run-script", body: "npm run-script lint", want: "r lint"},
		{name: "bun run", body: "bun run dev", want: "r dev"},
		{name: "multiple spaces", body: "npm   run   build", want: "r build"},
		{name: "env prefix preserved", body: "NODE_ENV=prod   npm run build", want: "NODE_ENV=prod   r build"},
		{name: "multiple env prefixes", body: "A=1 B=2 npm run build", want: "A=1 B=2 r build"},
		{name: "quoted env value", body: `NODE_ENV="prod mode" npm run build`, want: `NODE_ENV="prod mode" r build`},
		{
			name: "chained commands",
			body: "npm run a && npm run b; npm run c | cat",
			want: "r a && r b; r c | cat",
		},
		{name: "subshell", body: "(npm run build)", want: "(r build)"},
		{name: "nested subshell commands", body: "(npm run a; npm run b)", want: "(r a; r b)"},
		{name: "newline separated", body: "npm run a\nnpm run b\n", want: "r a\nr b\n"},
		{name: "dash dash followed by token", body: "npm run build -- --watch", want: "r build --watch"},
		{name: "dash dash trailing", body: "npm run build --", want: "r build"},
		{name: "dash dash before separator", body: "npm run build -- ; echo done", want: "r build ; echo done"},
		{name: "dash dash before and", body: "npm run build -- && npm run test", want: "r build && r test"},
		{name: "dash dash before pipe", body: "npm run build -- | cat", want: "r build | cat"},
		{name: "dash dash multiple trailing args", body: "npm run build -- --watch --flag", want: "r build --watch --flag"},
		{name: "run-script dash dash", body: "npm run-script build -- --watch", want: "r build --watch"},
		{name: "double quoted echo untouched", body: `echo "npm run build"`, want: `echo "npm run build"`},
		{name: "single quoted echo untouched", body: `echo 'npm run build'`, want: `echo 'npm run build'`},
		{name: "sh -c double quoted untouched", body: `sh -c "npm run build"`, want: `sh -c "npm run build"`},
		{name: "escaped double quotes untouched", body: `echo \"npm run build\"`, want: `echo \"npm run build\"`},
		{name: "escaped single quotes untouched", body: `echo \'npm run build\'`, want: `echo \'npm run build\'`},
		{name: "escaped quote inside double quotes", body: `echo "a \" npm run build"`, want: `echo "a \" npm run build"`},
		{name: "npm test untouched", body: "npm test", want: "npm test"},
		{name: "npm start untouched", body: "npm start", want: "npm start"},
		{name: "npm exec untouched", body: "npm exec foo", want: "npm exec foo"},
		{name: "npx untouched", body: "npx foo", want: "npx foo"},
		{name: "bun test untouched", body: "bun test", want: "bun test"},
		{name: "npm run alone untouched", body: "npm run", want: "npm run"},
		{name: "npm run with trailing spaces untouched", body: "npm run   ", want: "npm run   "},
		{name: "npm run silent flag untouched", body: "npm run --silent build", want: "npm run --silent build"},
		{name: "npm flag before run untouched", body: "npm --silent run build", want: "npm --silent run build"},
		{name: "npm run-script alone untouched", body: "npm run-script", want: "npm run-script"},
		{name: "bun run flag untouched", body: "bun run --watch dev", want: "bun run --watch dev"},
		{name: "quoted script name untouched", body: `npm run "build"`, want: `npm run "build"`},
		{name: "quoted command word untouched", body: `"npm" run build`, want: `"npm" run build`},
		{name: "sudo wrapper untouched", body: "sudo npm run build", want: "sudo npm run build"},
		{name: "comment line opaque", body: "# npm run build\nnpm run test", want: "# npm run build\nr test"},
		{name: "inline comment opaque", body: "echo hi # npm run build", want: "echo hi # npm run build"},
		{name: "trailing comment after command", body: "npm run build # comment", want: "r build # comment"},
		{name: "mixed only command positions", body: "echo npm run build; npm run dev", want: "echo npm run build; r dev"},
		{name: "env assignment argument untouched", body: "echo FOO=bar npm run build", want: "echo FOO=bar npm run build"},
		{name: "brace group", body: "{ npm run build; }", want: "{ r build; }"},
		{name: "brace word not separator", body: "echo { npm run build", want: "echo { npm run build"},
		{name: "redirection after command", body: "npm run build > out.txt", want: "r build > out.txt"},
		{name: "redirection before command", body: ">out.txt npm run build", want: ">out.txt r build"},
		{name: "fd redirection after command", body: "npm run build 2>&1", want: "r build 2>&1"},
		{name: "dash dash before redirection", body: "npm run build -- > out.txt", want: "r build > out.txt"},
		{name: "ampersand chain", body: "npm run a & bun run b || npm run c", want: "r a & r b || r c"},
		{name: "no space around pipe", body: "npm run build|cat", want: "r build|cat"},
		{name: "no space around and", body: "npm run build&&echo done", want: "r build&&echo done"},
		{name: "word with hash", body: "echo foo#bar npm run build", want: "echo foo#bar npm run build"},
		{name: "quotes mid word", body: `echo a"b npm run build"c`, want: `echo a"b npm run build"c`},
		{name: "escaped space in word", body: `echo npm\ run\ build`, want: `echo npm\ run\ build`},
		{name: "trailing separators preserved", body: "npm run build;", want: "r build;"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := RewriteScriptBody(tt.body); got != tt.want {
				t.Errorf("RewriteScriptBody(%q) = %q, want %q", tt.body, got, tt.want)
			}
		})
	}
}
