# Committer dans burrow

## Une fois par machine

Identité git (sans elle, `git commit` échoue avec « Author identity unknown ») :

```
git config user.name  "Ton Nom"
git config user.email "toi@example.com"
```

Sans `--global`, la config ne vaut que pour ce dépôt.

Accès au remote `origin` (`git@example.com:burrow.git`, en SSH). Installe ta clé sur le serveur
pour ne plus taper de mot de passe :

```
ssh-keygen -t ed25519            # si tu n'as pas encore de clé
ssh-copy-id git@example.com
ssh git@example.com true       # doit passer sans mot de passe
```

Sans clé, `git push` demande le mot de passe : lance-le depuis un vrai terminal, pas depuis un
outil sans TTY (il échoue avec `ssh_askpass: ... No such file or directory`).

## À chaque changement

1. **Une branche par changement**, pas de commit direct sur `main` :
   ```
   git switch -c fix/description-courte     # ou feat/…
   ```
2. **Compiler et tester avant de committer** (app Wails dans `desktop/`) :
   ```
   make -C desktop            # build pour cet OS (ajoute -tags webkit2_41 tout seul si besoin)
   make -C desktop test       # tests Go
   make -C desktop windows    # vérif + build Windows (Burrow.exe)
   ```
   `make -C desktop help` liste les cibles. Le Makefile ajoute `$(go env GOPATH)/bin` au PATH
   pour trouver `wails`.
   Puis quitter Burrow et le rouvrir pour essayer le changement.
3. **N'ajouter que les fichiers du changement.** Vérifier avec `git status` / `git diff`, puis :
   ```
   git add chemin/du/fichier
   ```
   Éviter `git add -A` : le dépôt contient souvent d'autres modifications en cours.
4. **Message de commit** : préfixe de zone, minuscule, à l'impératif, en anglais (comme l'historique) :
   ```
   desktop: send mouse-wheel reports when the app enables mouse tracking

   Pourquoi le changement, en quelques lignes si ce n'est pas évident.
   ```
   Préfixes utilisés : `desktop:` (app Wails), `portable:`, ou le nom du module touché.
5. **Pousser la branche** :
   ```
   git push -u origin fix/description-courte
   ```
6. **Fusionner dans `main`** une fois validé :
   ```
   git switch main && git merge --ff-only fix/description-courte && git push
   ```
