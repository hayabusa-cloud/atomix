# atomix

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/atomix.svg)](https://pkg.go.dev/code.hybscloud.com/atomix)
[![CI](https://github.com/hayabusa-cloud/atomix/actions/workflows/ci.yml/badge.svg)](https://github.com/hayabusa-cloud/atomix/actions/workflows/ci.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/atomix/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/atomix)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Opérations atomiques avec ordre mémoire explicite en Go.

[English](./README.md) | [简体中文](./README.zh-CN.md) | [Español](./README.es.md) | [日本語](./README.ja.md) | **Français**

## Présentation

Avec `atomix`, vous choisissez l’ordre mémoire de chaque opération atomique. Ce choix dépend des données que le lecteur doit pouvoir consulter lorsqu’il constate une mise à jour.

Pour [compter les octets](#compter-les-octets), `AddRelaxed` suffit si seul le total vous intéresse. Lorsque vous [publiez un message](#publier-un-message), le lecteur doit pouvoir en lire le contenu dès qu’il voit l’indicateur de disponibilité passer à vrai. Utilisez `StoreRelease` pour activer cet indicateur et `LoadAcquire` pour le consulter.

## Installation

Compilez `atomix` et les programmes qui l’utilisent avec le [compilateur Go d’Atomix](https://github.com/hayabusa-cloud/go/releases) basé sur Go 1.27 ou une version ultérieure. Après avoir [configuré le compilateur](#fonctions-intrinsèques-du-compilateur), ajoutez `atomix` à votre projet.

```bash
go get code.hybscloud.com/atomix
```

## Utilisation

### Compter les octets

Chaque appel à `AddRelaxed` renvoie le total cumulé. En ajoutant 64 octets, puis 128 de plus, on obtient successivement `64` et `192`.

```go
var bytes atomix.Uint64
fmt.Println(bytes.AddRelaxed(64))
fmt.Println(bytes.AddRelaxed(128))
```

### Publier un message

Le producteur écrit `"ping"` avant d’activer l’indicateur de disponibilité. Les deux appels à `tryRead`, avant et après `StoreRelease`, montrent à partir de quel moment le lecteur peut accéder au message.

```go
var message string
var ready atomix.Bool
tryRead := func() (string, bool) {
	if !ready.LoadAcquire() {
		return "", false
	}
	return message, true
}

message = "ping"
_, ok := tryRead()
fmt.Println(ok)

ready.StoreRelease(true)
fmt.Println(tryRead())
```

Le premier appel renvoie `false` sans lire `message`. Au deuxième appel, `LoadAcquire` observe la valeur `true` écrite par `StoreRelease`. Le lecteur peut alors lire `message` en toute sécurité et le programme affiche `ping true`.

Cet indicateur suffit pour transmettre un seul message. Avant de [réutiliser la même zone mémoire](agents/publication.md), le producteur doit aussi s’assurer que le lecteur a terminé.

Exécutez les [six exemples](example_test.go) depuis la racine du module `atomix`.

```bash
go test -timeout=120s -run '^Example' -v .
```

## Ordre mémoire

La bibliothèque standard de Go garantit la cohérence séquentielle de toutes les opérations de [`sync/atomic`](https://go.dev/ref/mem#atomic). Dans `atomix`, le suffixe d’une méthode permet de préciser l’ordre d’une opération, comme dans `LoadAcquire` et `StoreRelease`.

Pour les entiers et les booléens, `Load` et `Store` utilisent `Relaxed` par défaut. Les opérations de lecture-modification-écriture telles que `Add` et `Swap` utilisent `AcqRel` par défaut.

| Ordre | Garantie |
|---|---|
| `Relaxed` | L’accès est atomique pour les tailles prises en charge et n’impose aucun ordre aux autres accès mémoire. |
| `Acquire` | Empêche les accès suivants de passer avant cette opération. |
| `Release` | Empêche les accès précédents de passer après cette opération, sous réserve de la [restriction sur l’écriture de paires en arm64](#opérations-sur-128-bits). |
| `AcqRel` | Les deux garanties s’appliquent à une opération de lecture-modification-écriture. |

Pour publier des données, utilisez `StoreRelease`. Une mise à jour qui laisse la valeur inchangée peut se limiter à une lecture. Par exemple, `Max` et `Min` peuvent se terminer après une lecture en ordre relâché. Le compilateur peut aussi [réduire les opérations sur des constantes](intrinsics.md#constant-folding) comme `Add(0)` à de simples lectures.

## Opérations

Utilisez `CompareAndSwap` si vous avez seulement besoin de savoir si l’échange a réussi. En cas d’échec, `CompareExchange` vous permet de réutiliser la valeur observée à la tentative suivante.

| Opération | Résultat |
|---|---|
| `CompareAndSwap` | Indique si l’échange a réussi |
| `CompareExchange` | Valeur observée, que l’échange ait réussi ou échoué |
| `Swap`, `And`, `Or`, `Xor`, `Max`, `Min` | Valeur précédente |
| `Add` et `Sub` des types atomiques, ainsi que `Inc` et `Dec` sur 128 bits | Nouvelle valeur |
| Additions de `MemoryOrder` sur des champs de 32 ou 64 bits ou de type `uintptr` | Nouvelle valeur |
| `MemoryOrder.AddInt128` et `MemoryOrder.AddUint128` | Paire précédente |

### Réessayer une réservation

La première lecture indique que deux emplacements sont libres. L’appel à `CompareAndSwap` simule la réservation d’un emplacement par une autre goroutine avant l’entrée dans la boucle. L’échange réussit et le programme affiche `true`.

```go
var free atomix.Uint32
free.Store(2)
want := free.Load()
fmt.Println(free.CompareAndSwap(2, 1))

for want != 0 {
	seen := free.CompareExchange(want, want-1)
	if seen == want {
		fmt.Println("remaining", want-1)
		break
	}
	fmt.Println("retry", seen)
	want = seen
}
```

Le premier appel à `CompareExchange` attend `2` et observe `1`. La boucle affiche `retry 1` et réutilise la valeur observée pour réserver le dernier emplacement sans relire le compteur. Elle affiche alors `remaining 0`. Si elle observe zéro, elle s’arrête avant la soustraction.

## Types

Pour les champs individuels, utilisez `Bool`, `Int32`, `Uint32`, `Int64`, `Uint64` ou `Uintptr`. La valeur zéro est prête à l’emploi si l’alignement est correct. Alignez les mots de 32 bits sur 4 octets et ceux de 64 bits sur 8 octets, même sur un système 32 bits. Ne copiez jamais une valeur atomique après sa première utilisation.

Lorsque plusieurs cœurs mettent à jour des compteurs voisins, un espacement suffisant peut limiter le faux partage de lignes de cache. Dans un tableau de `Uint64Padded`, les compteurs sont espacés de `CacheLineSize` octets (64 octets). Pour aligner également le premier compteur sur cette limite, utilisez `PlaceCacheAlignedUint64`.

### Références Go

Pour partager une configuration entre plusieurs goroutines, publiez un pointeur vers un instantané immuable. `Pointer[T]` s’appuie sur `sync/atomic.Pointer[T]` et maintient l’objet accessible. Toutes ses méthodes garantissent la cohérence séquentielle, y compris celles qui portent le suffixe `Relaxed`.

```go
type Config struct{ Limit int }
var current atomix.Pointer[Config]
current.Store(&Config{Limit: 8})
snapshot := current.Load()

current.Store(&Config{Limit: 16})
fmt.Println(snapshot.Limit, current.Load().Limit)
```

Le remplacement de la configuration laisse intact l’instantané du lecteur. Sa limite reste à `8`, tandis qu’une nouvelle lecture donne `16`. Si vous devez modifier un objet publié, synchronisez séparément les accès à ses champs.

## API par pointeurs

Dans un tampon circulaire partagé, l’indice de fin peut déjà être défini comme un `uint32`. Les méthodes de `MemoryOrder` permettent d’agir directement sur ce champ. Ici, le producteur avance l’indice après avoir rempli le premier emplacement.

```go
var slots [2]uint32
var tail uint32
slots[0] = 42
atomix.Release.StoreUint32(&tail, 1)

n := atomix.Acquire.LoadUint32(&tail)
fmt.Println(slots[:n])
```

L’indice vaut `1`. Le lecteur ne lit donc que le premier emplacement et affiche `[42]`. Le deuxième emplacement n’a pas encore été publié.

Les opérations directes sur `*unsafe.Pointer` demandent une attention particulière, car elles peuvent contourner l’analyse d’échappement et les barrières d’écriture du ramasse-miettes. Maintenez l’objet en vie à une adresse stable indépendamment de l’emplacement du pointeur, jusqu’à ce que le pointeur ait été retiré et que tous les lecteurs aient fini d’utiliser l’objet. Chaque mise à jour, y compris l’effacement du pointeur, doit être sûre sans barrière d’écriture.

## Opérations sur 128 bits

`Uint128` et `Int128` reçoivent et renvoient deux mots de 64 bits, en commençant par le mot de poids faible. Les deux types exigent une zone accessible en écriture et alignée sur 16 octets. Comme Go ne garantit pas cet alignement pour une variable déclarée seule, l’exemple utilise `PlaceAlignedUint128`. Un tampon de 31 octets suffit pour les deux mots et jusqu’à 15 octets de remplissage.

```go
buf := make([]byte, 31)
_, v := atomix.PlaceAlignedUint128(buf, 0)
v.Store(^uint64(0), 0)

fmt.Println(v.Add(1, 0))
fmt.Println(atomix.Relaxed.AddUint128(v, 1, 0))
fmt.Println(v.Load())
```

Les deux additions affichent `0 1` pour des raisons différentes. `v.Add` produit une retenue dans le mot de poids fort et renvoie la paire mise à jour. `AddUint128` renvoie la paire telle qu’elle était avant la seconde addition. La lecture finale avec `Load` confirme le résultat `1 1`.

L’architecture cible détermine si une lecture concurrente des deux mots est atomique.

| Cible | Accès concurrent aux deux mots |
|---|---|
| amd64 | Accès atomique avec `CMPXCHG16B`. |
| arm64 | Par défaut, `CASP` exige LSE et les opérations alignées `LDP`/`STP` exigent LSE2 sur une mémoire de type Normal dont les attributs Inner et Outer sont tous deux Write-Back, comme le tas Go. |
| arm64 avec `-tags=atomix_llsc` | LSE est requis. Les lectures et les comparaisons qui échouent peuvent réécrire la paire observée. |
| riscv64, loong64 | LR/SC ou LL/SC sur le mot de poids faible peut laisser apparaître deux mots issus de mises à jour différentes. Tous les échanges de paires utilisent l’ordre relâché. Synchronisez les accès à la paire au niveau de l’appelant. |
| Autres cibles | L’implémentation de repli utilise `sync/atomic` pour les scalaires et accède aux deux mots de la paire séparément. Synchronisez les accès à la paire au niveau de l’appelant. |

Sur arm64, la compilation par défaut utilise `DMB ISHST` pour publier les écritures antérieures lors d’une écriture de 128 bits avec libération. Si une lecture doit précéder cette écriture, utilisez `Acquire` pour cette lecture.

## Fonctions intrinsèques du compilateur

Sous Linux ou WSL2, le programme d’installation utilise Go 1.27 ou une version ultérieure pour compiler la dernière version du compilateur d’Atomix. Une fois `curl`, `tar` et `shasum` installés, exécutez ces commandes à la racine du dépôt.

```bash
make install-compiler
export GOROOT="$HOME/sdk/go-atomix"
export PATH="$GOROOT/bin:$PATH"
export GOTOOLCHAIN=local
go version
```

Pour installer une version précise, exportez `COMPILER_TAG` avant d’exécuter `make install-compiler`, puis affectez `"$HOME/sdk/$COMPILER_TAG"` à `GOROOT`.

Une fois le compilateur installé, `make build` exécute `go vet` et compile le paquet. Utilisez `make test` pour lancer les tests avec l’option `-race`, `make verify` pour examiner le code assembleur généré et `make bench` pour lancer les tests de performance.

Sur amd64 et arm64 (Linux, macOS et FreeBSD), le compilateur insère directement les instructions pour les opérations prises en charge sur 32 bits, 64 bits et les mots de la taille d’un pointeur. Sous Linux, riscv64 et loong64 utilisent des routines en assembleur. Consultez la [table des instructions](intrinsics.md#instruction-mapping) pour voir comment chaque ordre est mis en œuvre.

## Licence

[MIT](LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
