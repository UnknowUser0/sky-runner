# Autocomplete bash untuk sky-agent. Dipasang installer; manual: source <(sky-agent completion)
_sky_agent() {
  local cur=${COMP_WORDS[COMP_CWORD]} words=
  if ((COMP_CWORD == 1)); then
    words="register unregister run start stop restart enable disable status logs stats disk upgrade completion version"
  else
    case ${COMP_WORDS[1]} in
      register) words="--controller --join --name" ;;
      unregister) words="--purge --yes --force" ;;
      logs) words="-f -n --since" ;;
      stats) words="--json" ;;
      disk) words="list add" ;;
      upgrade) words="--yes" ;;
    esac
  fi
  mapfile -t COMPREPLY < <(compgen -W "$words" -- "$cur")
}
complete -F _sky_agent sky-agent
