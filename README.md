# codable

Le client en ligne de commande de [Codable](https://app.codable-platform.com).

## Installer

macOS et Linux :

```sh
curl -fsSL https://github.com/MathisDev/cli-codable/releases/latest/download/install.sh | sh
```

Windows (PowerShell) :

```powershell
irm https://github.com/MathisDev/cli-codable/releases/latest/download/install.ps1 | iex
```

Relancer la même commande met à jour. Les fichiers sont aussi dans les Releases ; ils ne sont
pas signés par Apple ni Microsoft, donc un fichier téléchargé par le navigateur affiche un
avertissement.

## Se connecter

Copiez votre token d'accès dans la Console (Paramètres > Token d'accès), puis :

```sh
codable login
```

Le token est rangé dans le trousseau du système, ou à défaut dans un fichier lisible par vous
seul. **Il donne tous les droits sur votre compte.** `codable logout` l'efface du poste ; pour
le révoquer, régénérez-le dans la Console.

Dans une CI ou sur un serveur, posez plutôt la variable `CODABLE_TOKEN`.

## Utiliser

```sh
codable envs                              # vos environnements
codable status prod                       # état et adresses des composants
codable logs prod web -f                  # logs en direct
codable logs prod --since 2h -q erreur    # recherche
codable pipelines prod
codable restart prod web
codable images prod web                   # images déjà déployées
codable rollback prod web 12              # revenir à la révision 12
codable stop prod
codable start prod
codable secrets list prod
codable secrets set prod STRIPE_KEY       # valeur demandée, jamais affichée
codable exec prod web -- ls -la /app
codable api GET /namespaces               # n'importe quelle route de l'API
```

`prod` et `ns-<compte>-prod` désignent le même environnement. `--json` donne une sortie pour
les scripts ; `--yes` passe les confirmations. `codable <commande> --help` détaille le reste.

## Développer

```sh
go test ./...
scripts/build.sh 0.0.0-dev    # tous les systèmes, dans dist/
```

Publier : pousser un tag `v<version>`, GitHub Actions teste puis crée la Release.
