# `den up <nest> -- "<prompt>"` — design court

Date : 2026-12-02. Taille : petit changement. Syntaxe et refus de `--detach` validés par l'humain le
2026-12-02, en conversation.

## Intention

Un lanceur (Rex) ouvre un onglet par tâche et y lance un nest avec un premier prompt déjà soumis. La
session reste interactive : l'humain reprend la main dans l'onglet.

## Objectifs

- `den up <nest> [options] -- "<prompt>"` démarre Claude, attaché, avec ce prompt soumis.
- Un prompt multi-ligne, avec guillemets, backticks, `$` ou un `-` en tête, arrive inchangé.
- Même comportement avec et sans `add_dirs`. Sans prompt, `den up` ne change pas.

## Non-objectifs

- Le mode headless (`claude -p`) : spec séparée, à venir.
- Suivi de la session, fin de tâche, réponses automatiques : au lanceur.
- Les consentements de premier lancement de Claude Code : portés par un kit (`auto-consent`), hors den.

## Approches

1. **Retenue — `-- "<prompt>"`** : même séparateur que `den exec`.
2. Écartée — `--prompt "<texte>"` : équivalente, mais un second style d'argument.
3. Écartée — passer tout `argv` après `--` à claude : un drapeau pourrait défaire ceux du kit.

## Décisions

- Exactement un argument après `--`. Zéro, plusieurs, vide ou blanc : refus avant tout effet.
- `--detach` avec un prompt : refus. `--detach` ne démarre pas de session, le prompt serait perdu.
- Claude reçoit `-- <prompt>` après les `--add-dir` (mesuré : `--add-dir` avale un prompt nu).
- Le prompt vaut pour cet attachement : ni dans l'enregistrement, ni dans `configHash`.
- Sur une instance vivante, le prompt ouvre une nouvelle session Claude à côté des autres.
- Ajout de la revue de code (2026-12-02) : un prompt d'un seul mot (lettres et `-`) est refusé, car claude peut
  le lire comme une de ses sous-commandes.
