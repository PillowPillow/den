# `den task <nest> -- "<prompt>"` (headless) — design court

Date : 2026-12-02. Taille : petit changement. Les deux fonctionnements et l'approche 1 sont choisis par
l'humain. Tout ce qui porte **[choix]** est proposé par l'agent, pas encore validé.

## Intention

Lancer Claude sans terminal (`claude -p`) dans la VM d'un nest. L'appelant reçoit la réponse, puis la fin
du processus. Si den a monté la VM pour cet appel, den la démonte.

## Objectifs

- Pas d'instance : den la crée, exécute, puis la retire. VM existante : den exécute et la laisse.
- Le prompt arrive inchangé (mêmes règles et mêmes refus que P18). Rien n'entre dans l'enregistrement.
- stdout ne porte que la sortie de claude ; les messages de den vont sur stderr, comme `den exec`.

## Non-objectifs

- Détacher la tâche, la suivre, la relancer, la limiter en temps : à l'appelant.
- Code Mode : en `-p`, Claude Code 2.1.334 l'accepte seulement depuis le bloc `env` de `--settings` (lu
  dans le binaire, non exécuté). Le réglage d'un kit ne suffit pas. **[choix]** hors de cette version.
- Survivre à un `SIGKILL` de den : la VM reste, l'appel suivant la voit comme existante et la garde.

## Approches

1. **Retenue — den est l'intermédiaire.** den attend `sbx exec` et nettoie sur l'hôte.
2. Écartée pour le moment — script court passé par `sh -c` : signaux et distinction des échecs, mais du
   code à maintenir. On y revient si 1 ne suffit pas.
3. Écartée — script dans le kit den-claude : absent des VM déjà créées.

## Décisions

- **[choix]** Commande `den task`, options de `den exec`. Pas `den run` : ce nom existait en v1, remplacé par
  `den exec` (`docs/migrating-from-v1.md`).
- **[choix]** `--json` ajoute `--output-format json` : l'appelant distingue un résultat de claude d'un échec
  de den ou de sbx. Enregistrement JSON non examiné.
- Commande dans la VM : `claude --dangerously-skip-permissions -p --session-id <uuid>`, les `--add-dir` et
  la variable de `add_dirs` (par `sbx exec -e`), puis `-- <prompt>`. **[choix]** l'uuid est tiré par den
  à chaque appel : il nomme la transcription et identifie ce claude dans la VM.
- État au départ, et ce que den fait à la fin, quel que soit le statut de claude :
  - ni enregistrement ni VM : `den rm` sans `--force`, après une création réussie ;
  - VM existante, en marche ou arrêtée : den la laisse ;
  - enregistrement sans VM : den recrée la VM et la garde, l'enregistrement précède l'appel.
- `den rm` refuse (fichiers non commités…) : l'instance reste, la raison va sur stderr, le code de sortie
  reste celui de claude. Une création échouée laisse son enregistrement, comme aujourd'hui.
- Une autre session dans la VM : den cherche un autre claude avant de retirer. S'il en trouve un, ou si la
  recherche échoue, la VM reste et stderr le dit. Une petite course subsiste.
- Ctrl-C ou SIGTERM : nettoyage dans un contexte neuf. **[choix]** den arrête d'abord le claude de cet uuid
  (`pkill -f <uuid>`, sans script), y compris sur une VM existante, puis applique les règles ci-dessus.
- Code de sortie : celui de claude ; den qui échoue : 1 ; sbx qui ne peut pas exécuter : 125. Un 1 reste
  ambigu sans `--json`. C'est le coût connu de l'approche 1.

## À mesurer (VM jetable, accord de l'humain requis, rien n'est mesuré à ce jour)

- `sbx exec` tué : claude survit-il dans la VM ?
- `pgrep`/`pkill` dans l'image, et le nom du processus claude.
- stdin : den la transmet ; un appelant qui la garde ouverte fait-il attendre `claude -p` ?
- Les tâches de fond après le dernier tour (plafond de 600000 ms lu dans le binaire).
- Le code de sortie de `claude -p` en erreur.

## Au constructeur

`docs/commands.md`, sa copie (`task plugin-sync`), `CLAUDE.md` (liste des commandes) et une décision P19 dans
`2026-11-12-den-v2-0.md`.
