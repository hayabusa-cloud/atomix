# atomix

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/atomix.svg)](https://pkg.go.dev/code.hybscloud.com/atomix)
[![Go Report Card](https://goreportcard.com/badge/github.com/hayabusa-cloud/atomix)](https://goreportcard.com/report/github.com/hayabusa-cloud/atomix)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/atomix/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/atomix)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

**Langues:** [English](README.md) | [简体中文](README.zh-CN.md) | [日本語](README.ja.md) | [Español](README.es.md) | Français

Opérations atomiques avec ordonnancement mémoire explicite pour Go.

## Présentation

Le package `sync/atomic` de Go fournit des opérations atomiques avec cohérence séquentielle. Cette bibliothèque expose les ordonnancements du modèle mémoire C++11/C11 (Relaxed, Acquire, Release, AcqRel) via des implémentations spécifiques à l'architecture.

```go
import "code.hybscloud.com/atomix"

var counter atomix.Int64

// API basée sur méthodes avec suffixe d'ordonnancement
counter.AddRelaxed(1)    // Relaxed : aucune synchronisation
counter.Add(1)           // AcqRel : ordonnancement RMW par défaut

// API basée sur pointeurs pour mémoire brute
var flags int32
atomix.Relaxed.StoreInt32(&flags, 1)
val := atomix.Acquire.LoadInt32(&flags)
```

## Installation

```bash
go get code.hybscloud.com/atomix
```

**Prérequis :** Go 1.27+

## Ordonnancement Mémoire

La bibliothèque implémente quatre ordonnancements du modèle mémoire C++11 :

| Ordonnancement | Sémantique |
|----------------|------------|
| **Relaxed** | Atomicité uniquement. Aucune contrainte de synchronisation ou d'ordre. |
| **Acquire** | Les lectures et écritures ultérieures ne peuvent pas être réordonnées avant ce load. S'utilise en paire avec les stores Release. |
| **Release** | Publie les écritures précédentes pour un lecteur utilisant Acquire. Ordonne aussi les lectures précédentes, sauf pour les écritures de 128 bits de l’implémentation arm64 par défaut. |
| **AcqRel** | Combine les sémantiques Acquire et Release. Pour les opérations lecture-modification-écriture. |

### Sélection de l'Ordonnancement

Les méthodes sans suffixe garantissent au minimum les ordres mémoire suivants.
- Opérations Load : Relaxed
- Opérations Store : Relaxed
- Opérations lecture-modification-écriture : AcqRel

Utilisez `StoreRelease` et `LoadAcquire` pour publier des données entre goroutines. Sur arm64, `Uint64.LoadRelaxed` utilise `LDR` et `Uint64.LoadAcquire` utilise `LDAR`.

### Matrice de Sélection d'Ordonnancement

| Cas d'Usage | Ordonnancement | Raison |
|-------------|----------------|--------|
| Compteurs de statistiques | Relaxed | Pas de synchronisation nécessaire ; cohérence éventuelle acceptable |
| Comptage de références | AcqRel | Assure la visibilité de l'état de l'objet avant désallocation |
| Flags producteur-consommateur | Release/Acquire | Le producteur libère les données, le consommateur acquiert |
| Acquisition de spinlock | Acquire | Les lectures de section critique doivent voir les écritures précédentes |
| Libération de spinlock | Release | Les écritures de section critique doivent se terminer avant le déverrouillage |
| Verrous de séquence | AcqRel | Les deux directions nécessitent un ordonnancement |

## Types

### Types Valeur

| Type | Taille | Description |
|------|--------|-------------|
| `Bool` | 4 octets | Booléen atomique (soutenu par uint32) |
| `Int32`, `Uint32` | 4 octets | Entiers 32 bits |
| `Int64`, `Uint64` | 8 octets | Entiers 64 bits |
| `Uintptr` | 8 octets | Entier taille pointeur |
| `Pointer[T]` | 8 octets | Pointeur atomique générique |
| `Int128`, `Uint128` | 16 octets | Entiers 128 bits (requiert alignement 16 octets) |

Utilisez `Pointer[T]` pour les références Go. Il garde l’objet en vie et garantit la cohérence séquentielle même avec le suffixe `Relaxed`.

### Types avec Padding

Les variantes avec padding (`Int64Padded`, `Uint64Padded`, etc.) occupent une ligne de cache complète (64 octets) pour éviter le faux partage lorsque plusieurs variables atomiques sont accédées par différents cœurs CPU.

```go
// Sans padding : les variables peuvent partager une ligne de cache, causant de la contention
var a, b atomix.Int64  // Peuvent être adjacentes en mémoire

// Avec padding : chaque variable occupe sa propre ligne de cache
var a, b atomix.Int64Padded  // Séparation de 64 octets garantie
```

## Opérations

| Opération | Retourne | Description |
|-----------|----------|-------------|
| `Load` | valeur | Lecture atomique |
| `Store` | — | Écriture atomique |
| `Swap` | ancienne valeur | Échange atomique |
| `CompareAndSwap` | bool | Retourne true si l'échange a eu lieu |
| `CompareExchange` | ancienne valeur | Retourne la valeur précédente quel que soit le résultat |
| `Add`, `Sub` | nouvelle valeur | Arithmétique atomique |
| `Inc`, `Dec` | nouvelle valeur | Incrément/décrément atomique de 1 |
| `And`, `Or`, `Xor` | ancienne valeur | Opérations bit à bit atomiques |
| `Max`, `Min` | ancienne valeur | Maximum/minimum atomique |

**Sémantique des valeurs de retour :** Add/Sub/Inc/Dec sur les types wrapper et Add/Sub de l'API pointeurs pour 32/64/uintptr retournent la **nouvelle** valeur. `MemoryOrder.AddInt128` et `MemoryOrder.AddUint128` dans l'API pointeurs retournent l'**ancienne** valeur. Swap/And/Or/Xor/Max/Min retournent l'**ancienne** valeur.

### CompareAndSwap vs CompareExchange

```go
// CompareAndSwap : retourne succès/échec
if v.CompareAndSwap(old, new) {
    // Succès
}

// CompareExchange : retourne la valeur précédente (permet des boucles CAS sans Load séparé)
for {
    old := v.Load()
    new := transform(old)
    if v.CompareExchange(old, new) == old {
        break  // Succès
    }
}
```

## API Pointeurs

Pour l'interopération avec des régions mappées en mémoire, mémoire partagée, ou anneaux io_uring :

```go
var flags int32

atomix.Relaxed.StoreInt32(&flags, 1)
val := atomix.Acquire.LoadInt32(&flags)
atomix.Release.CompareAndSwapInt32(&flags, 0, 1)
```

L'API pointeurs opère sur des `*int32`, `*int64`, etc., bruts plutôt que des types wrapper. Utile quand les variables atomiques ne peuvent pas utiliser de types wrapper (ex., champs dans des structures partagées avec le noyau).

Les méthodes de `MemoryOrder` sur `*unsafe.Pointer` peuvent omettre la barrière d’écriture du ramasse-miettes. Gardez l’objet en vie à une adresse stable par un autre moyen tant que son pointeur est stocké et jusqu’à ce que tous les lecteurs aient fini de l’utiliser. Toute mise à jour, y compris la remise à `nil`, doit être sûre sans cette barrière.

## Opérations 128 bits

Les opérations atomiques 128 bits requièrent un alignement de 16 octets. Utiliser les helpers de placement pour la mémoire partagée :

```go
buf := make([]byte, 32)
_, ptr := atomix.PlaceAlignedUint128(buf, 0)
ptr.Store(lo, hi)

var v atomix.Uint128  // S'assurer que cette variable est placée à une adresse alignée sur 16 octets
v.Store(lo, hi)
```

| Architecture | Implémentation 128 bits |
|--------------|-------------------------|
| amd64 | `LOCK CMPXCHG16B` |
| arm64 | `LDP`/`STP` et `CASP` |
| riscv64, loong64 | LR/SC sur les 64 bits bas pour riscv64 ou LL/SC pour loong64 ; pas de vraie atomicité 128 bits |

Sur riscv64 et loong64, `SwapAcquire`, `SwapRelease` et `SwapAcqRel` pour les valeurs 128 bits suivent la même voie relaxed de swap du mot bas ; utilisez une primitive de synchronisation 32/64 bits séparée ou une synchronisation externe lorsqu'une publication acquire/release est requise.

**Note :** Les atomiques 128 bits sont principalement utiles pour les patterns de CAS double mot (ex., structures de données lock-free avec compteurs de version).

## Implémentation par Architecture

### x86-64 (TSO)

x86-64 fournit Total Store Ordering (TSO), un modèle mémoire fort où :
- Toutes les charges ont une sémantique acquire implicite
- Tous les stores ont une sémantique release implicite
- L'ordonnancement store-load requiert une barrière explicite (MFENCE) ou instruction verrouillée

Par conséquent, toutes les variantes d'ordonnancement compilent vers un code machine identique sur x86-64. Le rôle principal de l'ordonnancement explicite sur x86-64 est la documentation et la portabilité.

| Opération | Instruction | Notes |
|-----------|-------------|-------|
| Load | `MOV` | Accès mémoire simple |
| Store | `MOV` | Accès mémoire simple |
| Add | `LOCK XADD` | L'instruction retourne l'opérande précédent ; les API Add qui promettent la nouvelle valeur la calculent après l'instruction |
| Swap | `XCHG` | LOCK implicite |
| CAS | `LOCK CMPXCHG` | |
| And/Or/Xor | boucle `LOCK CMPXCHG` | Retourne l'ancienne valeur via boucle CAS |
| CAS128 | `LOCK CMPXCHG16B` | |

Load et Store sont implémentés en Go pur pour l'inlining du compilateur.

### ARM64 (Faiblement Ordonné)

arm64 utilise les instructions LSE pour les opérations atomiques de 32 et 64 bits. Le suffixe indique l’ordre mémoire.

**Signification des suffixes :** Sans suffixe = Relaxed, `A` = Acquire, `L` = Release, `AL` = Acquire-Release

| Opération | Relaxed | Acquire | Release | AcqRel |
|-----------|---------|---------|---------|--------|
| Load | `LDR` | `LDAR` | — | — |
| Store | `STR` | — | `STLR` | — |
| Add | `LDADD` | `LDADDA` | `LDADDL` | `LDADDAL` |
| CAS | `CAS` | `CASA` | `CASL` | `CASAL` |
| Swap | `SWP` | `SWPA` | `SWPL` | `SWPAL` |
| And | `LDCLR`† | `LDCLRA` | `LDCLRL` | `LDCLRAL` |
| Or | `LDSET` | `LDSETA` | `LDSETL` | `LDSETAL` |
| Xor | `LDEOR` | `LDEORA` | `LDEORL` | `LDEORAL` |

† `LDCLR` efface les bits (AND avec complément). Pour implémenter `And(mask)`, passer `~mask`.

Les load/store relâchés sont implémentés en Go pur pour l'inlining. Les autres ordonnancements utilisent de l'assembleur avec les instructions LSE.

#### Opérations 128 bits

| Tag de Build | Instructions | Matériel Cible |
|--------------|--------------|----------------|
| (par défaut) | `LDP`/`STP`, `CASP` | ARMv8.4+ avec LSE2 |
| `-tags=atomix_llsc` | `LDXP`/`STXP` | Anciens processeurs arm64 avec LSE |

Par défaut, les lectures et écritures de paires alignées requièrent de la mémoire Normal avec une politique Write-Back aux niveaux interne et externe, comme le tas de Go. Une écriture release de 128 bits publie les écritures précédentes avec `DMB ISHST`. Pour ordonner une lecture avant cette écriture, effectuer cette lecture avec acquire. Le chemin LL/SC exige une mémoire accessible en écriture même pour une lecture ou un échec de compare-exchange.

### RISC-V 64 bits

RISC-V RVWMO (Ordonnancement Mémoire Faible) utilise des instructions fence explicites :

| Opération | Implémentation |
|-----------|----------------|
| Load Relaxed | `LD` |
| Load Acquire | `LD` + `FENCE R,RW` |
| Store Relaxed | `SD` |
| Store Release | `FENCE RW,W` + `SD` |
| RMW | Instructions `AMO` avec modificateurs `.aq`/`.rl` |

Les opérations 128 bits utilisent une émulation LR/SC sur les 64 bits bas et peuvent présenter des lectures déchirées.

### LoongArch 64 bits

LoongArch utilise des instructions DBAR (barrière de données) :

| Opération | Implémentation |
|-----------|----------------|
| Load Relaxed | `LD.D` |
| Load Acquire | `LD.D` + `DBAR` |
| Store Relaxed | `ST.D` |
| Store Release | `DBAR` + `ST.D` |
| RMW | Instructions `AM*_DB` |

Les opérations 128 bits utilisent une émulation LL/SC sur les 64 bits bas et peuvent présenter des lectures déchirées.

### Fallback

Les architectures non supportées utilisent `sync/atomic`, qui fournit la cohérence séquentielle. Les opérations 128 bits sur les architectures fallback **ne sont pas atomiques** (deux opérations 64 bits séparées).

## Fondement de la Conception

### Ordonnancement Mémoire Explicite

1. **Sélection d'instructions sur architectures faibles** : ARM64/RISC-V sélectionnent des instructions différentes selon les exigences d'ordonnancement
2. **Documentation** : Le suffixe d'ordonnancement documente l'intention de synchronisation
3. **Portabilité** : Le code spécifie explicitement les exigences plutôt que de dépendre de garanties spécifiques à l'architecture
4. **Correction** : Rend les décisions d'ordonnancement mémoire explicites et vérifiables

### Comparaison avec sync/atomic

sync/atomic fournit un ordonnancement séquentiellement cohérent unique pour toutes les opérations :
- Contrat d'ordonnancement unique entre opérations
- Comportement portable entre architectures Go
- Aucune sélection d'ordonnancement par opération

atomix cible :
- Structures de données lock-free
- Interopération avec le noyau ou interfaces matérielles (io_uring, mémoire partagée)
- Ports C/C++ qui portent déjà un ordonnancement mémoire explicite
- Chemins ARM64/RISC-V où l'ordonnancement explicite contrôle la sélection d'instructions

## Support des Plateformes

| Plateforme | Implémentation |
|------------|----------------|
| linux/amd64 | Assembleur natif |
| linux/arm64 | ARMv8.4+ avec LSE2 par défaut |
| linux/riscv64 | Assembleur natif (128 bits émulé) |
| linux/loong64 | Assembleur natif (128 bits émulé) |
| darwin/amd64, darwin/arm64 | Assembleur natif |
| freebsd/amd64, freebsd/arm64 | Assembleur natif |
| Autres | Repli sur sync/atomic |

## Intrinsèques du Compilateur

atomix fournit un compilateur Go personnalisé qui émet des instructions atomiques en ligne au lieu d'appels de fonction. Cela transforme les appels de fonction en instructions CPU uniques, éliminant le surcoût d'appel.

### Flux du Compilateur

```bash
# Installer le dernier compilateur Atomix, ou exporter COMPILER_TAG pour choisir une version
make install-compiler

# Compiler avec intrinsèques
make build

# Tester avec les intrinsèques (délai de 120s)
make test

# Exécuter les benchmarks avec un délai plus long
make bench

# Vérifier que les intrinsèques sont appliqués
make verify
```

### Ce Que Fait le Compilateur

Le compilateur personnalisé ajoute des opérations SSA pour les intrinsèques atomix :

| Opération | x86-64 | ARM64 |
|-----------|--------|-------|
| Load (Relaxed) | `MOV` | `LDR` |
| Load (Acquire) | `MOV` | `LDAR` |
| Store (Relaxed) | `MOV` | `STR` |
| Store (Release) | `MOV` | `STLR` |
| Add (AcqRel) | `LOCK XADD` | `LDADDAL` |
| CAS | `LOCK CMPXCHG` | `CASAL` |

**Optimisation x86-64 TSO :** Les stores Release utilisent un `MOV` simple au lieu de `XCHG`, exploitant le Total Store Ordering de x86-64 qui fournit une sémantique release implicite pour tous les stores.

### Configuration Manuelle du Compilateur

Pour une compilation manuelle, donnez à `COMPILER_TAG` la valeur du tag d’une version du compilateur Atomix basée sur Go 1.27 ou ultérieur. [Versions du compilateur](https://github.com/hayabusa-cloud/go/releases)

```bash
# Cloner le compilateur avec intrinsèques
sdk="$HOME/sdk/$COMPILER_TAG"
git clone --branch "$COMPILER_TAG" --depth 1 https://github.com/hayabusa-cloud/go.git "$sdk"

# Compiler le compilateur
(cd "$sdk/src" && ./make.bash)

# Utiliser pour atomix
GOTOOLCHAIN=local GOROOT="$sdk" "$sdk/bin/go" build ./...
```

Voir [intrinsics.md](./intrinsics.md) pour la documentation détaillée de l'implémentation.

## Licence

MIT — voir [LICENSE](./LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com/)
