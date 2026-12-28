#compdef reclaim
# zsh completion for reclaim

_reclaim_units() {
    local -a ids
    ids=(${(f)"$(reclaim __units 2>/dev/null)"})
    _describe 'unit' ids
}

_reclaim() {
    local -a cmds clean_flags groups
    cmds=(
        'clean:report reclaimable space, or reclaim it with --apply'
        'status:show filesystems and disk pressure'
        'analyze:list the largest directories, deleting nothing'
        'history:show what past runs deleted'
        'index:snapshot where the space is'
        'version:print the version'
        'completion:print a shell completion script'
    )
    groups=(gradle maven jetbrains browsers playwright docker docker-containers docker-volumes
            steam-compatdata timemachine site-data claude-vm system claude-jobs claude-plugins claude-history
            heavy flatpak kernels models xcode simulators obsolete trash
            mise asdf android-avd podman podman-containers podman-volumes orbstack colima lima kiri)
    clean_flags=(
        '--apply[actually delete]'
        '--yes[do not prompt]'
        '--free[clean until SIZE is free]:size'
        '--auto[pick a target from disk pressure]'
        '--below[do nothing unless free space is under SIZE]:size'
        '--tier[highest tier to run]:tier'
        '--allow-lossy[permit units that destroy information]'
        '--discover[claim caches with no hardcoded rule]'
        '--json[machine-readable output]'
        '--workers[parallel probe workers]:count'
        '--sites-idle[include trees of projects idle N days]:days'
        '--sites-root[where projects live]:directory:_files -/'
        '--only[restrict to these unit ids]:unit:_reclaim_units'
        '--exclude[drop these unit ids]:unit:_reclaim_units'
        '--with[opt-in flag by name]:group:(gradle maven jetbrains browsers playwright docker docker-containers docker-volumes steam-compatdata timemachine site-data claude-vm system claude-jobs claude-plugins claude-history heavy flatpak kernels models xcode simulators obsolete trash mise asdf android-avd podman podman-containers podman-volumes orbstack colima lima kiri)'
        '--gradle[opt in to gradle units]'
        '--maven[opt in to maven units]'
        '--jetbrains[opt in to jetbrains units]'
        '--browsers[opt in to browser units]'
        '--playwright[opt in to playwright units]'
        '--docker[opt in to docker units]'
        '--docker-containers[opt in to removing stopped docker containers]'
        '--docker-volumes[opt in to docker volume units]'
        '--steam-compatdata[opt in to Steam Proton prefixes]'
        '--timemachine[opt in to thinning Time Machine local snapshots]'
        '--claude-vm[opt in to Claude VM units]'
        '--system[opt in to system units]'
        '--claude-jobs[opt in to Claude job units]'
        '--claude-plugins[opt in to Claude plugin units]'
        '--site-data[opt in to web apps offline storage (lossy)]'
        '--claude-history[opt in to Claude transcript units]'
        '--heavy[opt in to large discovered caches]'
        '--flatpak[opt in to removing unused flatpak runtimes]'
        '--kernels[opt in to superseded kernels]'
        '--models[opt in to model stores]'
        '--xcode[opt in to Xcode derived data, device support and archives]'
        '--simulators[opt in to simulator devices]'
        '--obsolete[opt in to leftover config and old rotated logs]'
        '--trash[opt in to emptying the trash]'
        '--mise[opt in to mise installed tools]'
        '--asdf[opt in to asdf installed tools]'
        '--android-avd[opt in to Android emulator devices]'
        '--podman[opt in to podman units]'
        '--podman-containers[opt in to removing stopped podman containers]'
        '--podman-volumes[opt in to podman volume units]'
        '--orbstack[opt in to the OrbStack VM disk]'
        '--colima[opt in to the Colima VM disk]'
        '--lima[opt in to Lima VM disks]'
        '--kiri[opt in to Kiri scanner data and unused VM space]'
    )

    if (( CURRENT == 2 )); then
        _describe 'command' cmds
        return
    fi

    case "${words[2]}" in
        clean)      _arguments $clean_flags ;;
        analyze)    _arguments '--min[only report dirs at least this large]:size' \
                                '--installers[also report stale downloads]' \
                                '--older[days before an installer is stale]:days' \
                                '--apps[also report applications unused for a long time]' \
                                '--idle[days unused before an app is reported]:days' \
                                '--remove[choose idle apps to uninstall, interactive]' \
                                '--json[machine-readable output]' ;;
        history)    _arguments '-n[how many entries]:count' ;;
        index)      _arguments '--full[re-read every directory instead of only changed ones]' \
                                '--root[index only this directory]:directory:_files -/' \
                                '--workers[parallel walkers]:count' ;;
        completion) _values 'shell' bash zsh fish ;;
    esac
}

_reclaim "$@"
