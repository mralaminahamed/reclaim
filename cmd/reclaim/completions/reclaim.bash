# bash completion for reclaim
#
# Unit ids come from the binary rather than a list baked in here: which units
# exist depends on what is installed, and a hardcoded list would go stale on the
# first machine that differs.

_reclaim() {
    local cur prev cmds
    cur="${COMP_WORDS[COMP_CWORD]}"
    prev="${COMP_WORDS[COMP_CWORD-1]}"
    cmds="clean status analyze history index version completion"

    if [ "$COMP_CWORD" -eq 1 ]; then
        COMPREPLY=( $(compgen -W "$cmds" -- "$cur") )
        return
    fi

    case "$prev" in
        --only|--exclude)
            COMPREPLY=( $(compgen -W "$(reclaim __units 2>/dev/null)" -- "$cur") )
            return
            ;;
        --with)
            COMPREPLY=( $(compgen -W "gradle maven jetbrains browsers playwright docker docker-containers docker-volumes steam-compatdata timemachine site-data claude-vm system claude-jobs claude-plugins claude-history heavy flatpak kernels models xcode simulators obsolete trash mise asdf android-avd podman podman-containers podman-volumes orbstack colima lima kiri" -- "$cur") )
            return
            ;;
        completion)
            COMPREPLY=( $(compgen -W "bash zsh fish" -- "$cur") )
            return
            ;;
        --sites-root|--root)
            COMPREPLY=( $(compgen -d -- "$cur") )
            return
            ;;
        --free|--below|--tier|--workers|--sites-idle|--min|--older|--idle|-n)
            return
            ;;
    esac

    case "${COMP_WORDS[1]}" in
        clean)
            COMPREPLY=( $(compgen -W "--apply --yes --free --auto --below --tier --allow-lossy \
                --discover --json --workers --sites-idle --sites-root --only --exclude --with \
                --gradle --maven --jetbrains --browsers --playwright --docker --docker-containers --docker-volumes \
                --steam-compatdata --timemachine --site-data --claude-vm --system --claude-jobs --claude-plugins --claude-history \
                --heavy --flatpak --kernels --models --xcode --simulators --obsolete --trash \
                --mise --asdf --android-avd --podman --podman-containers --podman-volumes --orbstack --colima --lima --kiri" -- "$cur") )
            ;;
        analyze)
            COMPREPLY=( $(compgen -W "--min --installers --older --apps --idle --remove --json" -- "$cur") )
            ;;
        history)
            COMPREPLY=( $(compgen -W "-n" -- "$cur") )
            ;;
        index)
            COMPREPLY=( $(compgen -W "--full --root --workers" -- "$cur") )
            ;;
    esac
}

complete -F _reclaim reclaim
