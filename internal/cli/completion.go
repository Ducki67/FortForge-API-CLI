package cli

import (
	"errors"
	"fmt"
	"strings"
)

func (a *App) cmdCompletion(args []string) error {
	if len(args) != 1 {
		return errors.New("usage: fortforge completion bash|zsh|fish|powershell")
	}
	shell := strings.ToLower(strings.TrimSpace(args[0]))
	switch shell {
	case "bash":
		fmt.Fprint(a.Out, bashCompletionScript)
	case "zsh":
		fmt.Fprint(a.Out, zshCompletionScript)
	case "fish":
		fmt.Fprint(a.Out, fishCompletionScript)
	case "powershell", "pwsh":
		fmt.Fprint(a.Out, powershellCompletionScript)
	default:
		return fmt.Errorf("unsupported shell %q (use bash, zsh, fish or powershell)", args[0])
	}
	return nil
}

const bashCompletionScript = `# fortforge bash completion
_fortforge_completions() {
    local cur prev words cword
    _init_completion || return
    local commands="builds build full search download tags stats archive meta openapi shop aes changes completion console version help ls list get dl"
    if [[ $cword -eq 1 ]]; then
        COMPREPLY=( $(compgen -W "$commands" -- "$cur") )
        return
    fi
    COMPREPLY=( $(compgen -W "--json --compact --verbose --api-key --base-url --timeout --version -j -v" -- "$cur") )
}
complete -F _fortforge_completions fortforge
`

const zshCompletionScript = `#compdef fortforge
_fortforge() {
    local -a commands
    commands=(
        'builds:List builds'
        'build:Show one build'
        'full:List full partner build records'
        'search:Search builds'
        'download:Get a download link'
        'tags:List tags'
        'stats:Show catalogue statistics'
        'archive:List archive files'
        'meta:Show API capabilities'
        'openapi:Show OpenAPI description'
        'shop:Show item shop JSON'
        'aes:List AES records'
        'changes:Read the change feed'
        'completion:Print a shell completion script'
        'console:Start the interactive console'
        'version:Print the version'
        'help:Show help'
    )
    _describe 'command' commands
}
compdef _fortforge fortforge
`

const fishCompletionScript = `# fortforge fish completion
complete -c fortforge -f
complete -c fortforge -n '__fish_use_subcommand' -a 'builds build full search download tags stats archive meta openapi shop aes changes completion console version help'
complete -c fortforge -l json -s j -d 'Output JSON'
complete -c fortforge -l compact -d 'Compact JSON output'
complete -c fortforge -l verbose -s v -d 'Log requests to stderr'
complete -c fortforge -l api-key -d 'Partner API key'
complete -c fortforge -l base-url -d 'API base URL'
complete -c fortforge -l timeout -d 'HTTP timeout'
`

const powershellCompletionScript = `# fortforge PowerShell completion
Register-ArgumentCompleter -Native -CommandName fortforge -ScriptBlock {
    param($wordToComplete, $commandAst, $cursorPosition)
    $commands = @('builds','build','full','search','download','tags','stats','archive','meta','openapi','shop','aes','changes','completion','console','version','help')
    $commands | Where-Object { $_ -like "$wordToComplete*" } | ForEach-Object {
        [System.Management.Automation.CompletionResult]::new($_, $_, 'ParameterValue', $_)
    }
}
`
