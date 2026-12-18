# atomix

[![Go Reference](https://pkg.go.dev/badge/code.hybscloud.com/atomix.svg)](https://pkg.go.dev/code.hybscloud.com/atomix)
[![CI](https://github.com/hayabusa-cloud/atomix/actions/workflows/ci.yml/badge.svg)](https://github.com/hayabusa-cloud/atomix/actions/workflows/ci.yml)
[![Codecov](https://codecov.io/gh/hayabusa-cloud/atomix/graph/badge.svg)](https://codecov.io/gh/hayabusa-cloud/atomix)
[![License: MIT](https://img.shields.io/badge/License-MIT-blue.svg)](LICENSE)

Operaciones atómicas con orden de memoria explícito en Go.

[English](./README.md) | [简体中文](./README.zh-CN.md) | **Español** | [日本語](./README.ja.md) | [Français](./README.fr.md)

## Descripción general

Con `atomix` puedes elegir el orden de memoria de cada operación atómica. La elección depende de qué datos necesita ver el lector cuando detecta una actualización.

Para [contar bytes](#contar-bytes), basta con `AddRelaxed` si solo importa el total. Al [publicar un mensaje](#publicar-un-mensaje), el lector que ve la señal de disponibilidad también debe poder leer el mensaje. Activa la señal con `StoreRelease` y compruébala con `LoadAcquire`.

## Instalación

Compila `atomix` y los programas que lo usan con el [compilador Go de Atomix](https://github.com/hayabusa-cloud/go/releases) basado en Go 1.27 o posterior. Después de [configurar el compilador](#funciones-intrínsecas-del-compilador), añade `atomix` a tu proyecto.

```bash
go get code.hybscloud.com/atomix
```

## Uso

### Contar bytes

Cada llamada a `AddRelaxed` devuelve el total acumulado. Al sumar 64 bytes y luego otros 128, se obtienen `64` y `192`.

```go
var bytes atomix.Uint64
fmt.Println(bytes.AddRelaxed(64))
fmt.Println(bytes.AddRelaxed(128))
```

### Publicar un mensaje

El productor escribe `"ping"` antes de activar la señal de disponibilidad. Las dos llamadas a `tryRead`, una antes de `StoreRelease` y otra después, muestran a partir de qué momento el lector puede acceder al mensaje.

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

La primera llamada devuelve `false` sin leer `message`. En la segunda, `LoadAcquire` observa el valor `true` escrito por `StoreRelease`. El lector ya puede leer el mensaje de forma segura y el programa imprime `ping true`.

Para entregar un único mensaje basta con esta señal. Antes de [reutilizar la misma memoria](agents/publication.md), el productor también debe asegurarse de que el lector haya terminado.

Ejecuta los [seis ejemplos](example_test.go) desde la raíz del módulo `atomix`.

```bash
go test -timeout=120s -run '^Example' -v .
```

## Orden de memoria

La biblioteca estándar de Go garantiza la consistencia secuencial de todas las operaciones de [`sync/atomic`](https://go.dev/ref/mem#atomic). En `atomix`, el sufijo de un método permite elegir el orden de cada operación, como en `LoadAcquire` y `StoreRelease`.

Para enteros y booleanos, `Load` y `Store` usan `Relaxed` de forma predeterminada. Las operaciones de lectura, modificación y escritura, como `Add` y `Swap`, usan `AcqRel` por defecto.

| Orden | Garantía |
|---|---|
| `Relaxed` | El acceso es atómico para los anchos admitidos. No impone un orden a los demás accesos a memoria. |
| `Acquire` | Impide que los accesos posteriores se adelanten a esta operación. |
| `Release` | Impide que los accesos anteriores se retrasen hasta después de esta operación, con una [salvedad para la escritura de pares en arm64](#operaciones-de-128-bits). |
| `AcqRel` | Combina ambas garantías en una operación de lectura, modificación y escritura. |

Usa `StoreRelease` para publicar datos. Si una actualización deja el valor intacto, puede reducirse a una sola lectura. Por ejemplo, `Max` y `Min` pueden terminar tras una lectura relajada. El compilador también puede [convertir operaciones con constantes](intrinsics.md#constant-folding) como `Add(0)` en lecturas.

## Operaciones

Usa `CompareAndSwap` si solo necesitas saber si el intercambio tuvo éxito. En un bucle de reintentos, `CompareExchange` permite reutilizar el valor observado en el intento fallido.

| Operación | Resultado |
|---|---|
| `CompareAndSwap` | Indica si se realizó el intercambio |
| `CompareExchange` | Valor observado, tanto si se realizó el intercambio como si falló |
| `Swap`, `And`, `Or`, `Xor`, `Max`, `Min` | Valor anterior |
| `Add` y `Sub` de los tipos atómicos, además de `Inc` y `Dec` para 128 bits | Valor actualizado |
| Sumas de `MemoryOrder` sobre campos de 32 o 64 bits y de tipo `uintptr` | Valor actualizado |
| `MemoryOrder.AddInt128` y `MemoryOrder.AddUint128` | Par anterior |

### Reintentar una reserva

La primera lectura indica que hay dos posiciones libres. La llamada a `CompareAndSwap` simula que otra goroutine reserva una de ellas antes de que empiece el bucle. El intercambio tiene éxito y el programa imprime `true`.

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

La primera llamada a `CompareExchange` espera `2` y encuentra `1`. El bucle imprime `retry 1` y usa ese valor para reservar la última posición sin volver a leer el contador. Al conseguirlo, imprime `remaining 0`. Si el bucle observa un cero, sale antes de restar.

## Tipos

Para campos individuales, usa `Bool`, `Int32`, `Uint32`, `Int64`, `Uint64` o `Uintptr`. Con la alineación adecuada, el valor cero está listo para usarse. Alinea las palabras de 32 bits a 4 bytes y las de 64 bits a 8 bytes, incluso en sistemas de 32 bits. Nunca copies un valor atómico después del primer uso.

Cuando varios núcleos actualizan contadores adyacentes, el relleno puede reducir la falsa compartición de líneas de caché. En un arreglo de `Uint64Padded`, la distancia entre contadores es de `CacheLineSize` bytes (64 bytes). Usa `PlaceCacheAlignedUint64` si también necesitas alinear el primero.

### Referencias de Go

Para compartir una configuración entre goroutines, publica un puntero a una instantánea inmutable. `Pointer[T]` usa `sync/atomic.Pointer[T]` y mantiene el objeto al alcance del recolector de basura. Todos sus métodos ofrecen consistencia secuencial, incluidos los que llevan el sufijo `Relaxed`.

```go
type Config struct{ Limit int }
var current atomix.Pointer[Config]
current.Store(&Config{Limit: 8})
snapshot := current.Load()

current.Store(&Config{Limit: 16})
fmt.Println(snapshot.Limit, current.Load().Limit)
```

Al sustituir la configuración, la instantánea del lector conserva el límite de `8`. Una nueva lectura devuelve `16`. Si necesitas modificar los campos de un objeto publicado, sincroniza el acceso a esos campos por separado.

## API de punteros

En un búfer circular compartido, el índice de cola puede estar definido como `uint32`. Los métodos de `MemoryOrder` permiten operar directamente sobre ese campo. En este ejemplo, el productor avanza el índice después de escribir en la primera posición.

```go
var slots [2]uint32
var tail uint32
slots[0] = 42
atomix.Release.StoreUint32(&tail, 1)

n := atomix.Acquire.LoadUint32(&tail)
fmt.Println(slots[:n])
```

El lector observa que el índice vale `1`, así que solo lee la primera posición e imprime `[42]`. La segunda aún no se ha publicado.

Los punteros sin tipo requieren especial cuidado. Las operaciones sobre `*unsafe.Pointer` pueden eludir el análisis de escape y las barreras de escritura del recolector de basura. Mantén el objeto vivo en una dirección estable sin depender de la posición que guarda el puntero. Hazlo hasta que se retire el puntero y todos los lectores hayan terminado de usar el objeto. Cada actualización, incluido el borrado del puntero, debe ser segura sin barrera de escritura.

## Operaciones de 128 bits

`Uint128` e `Int128` reciben y devuelven dos palabras de 64 bits, primero la de menor peso. Ambos tipos requieren memoria escribible alineada a 16 bytes. Como Go no garantiza esa alineación al declarar una variable, el ejemplo usa `PlaceAlignedUint128`. En un búfer de 31 bytes caben las dos palabras y hasta 15 bytes de relleno.

```go
buf := make([]byte, 31)
_, v := atomix.PlaceAlignedUint128(buf, 0)
v.Store(^uint64(0), 0)

fmt.Println(v.Add(1, 0))
fmt.Println(atomix.Relaxed.AddUint128(v, 1, 0))
fmt.Println(v.Load())
```

Ambas sumas imprimen `0 1` por motivos distintos. `v.Add` genera un acarreo a la palabra de mayor peso y devuelve el par actualizado. `AddUint128` devuelve el par anterior a la segunda suma. La lectura final con `Load` confirma el resultado `1 1`.

La arquitectura de destino determina si los lectores pueden leer ambas palabras en una sola operación atómica.

| Plataforma | Acceso simultáneo a las dos palabras |
|---|---|
| amd64 | Atómico con `CMPXCHG16B`. |
| arm64 | La implementación predeterminada requiere LSE para `CASP` y LSE2 para `LDP`/`STP` alineadas en memoria de tipo Normal con cachés interna y externa de escritura diferida (Write-Back), como el heap de Go. |
| arm64 con `-tags=atomix_llsc` | Requiere LSE. Las lecturas y las comparaciones fallidas pueden volver a escribir el par observado. |
| riscv64, loong64 | LR/SC o LL/SC sobre la palabra baja permite que las palabras provengan de actualizaciones distintas. Todos los intercambios de pares usan el orden relajado. Sincroniza el acceso al par externamente. |
| Otras plataformas | Se usa `sync/atomic` para valores escalares y se accede a cada palabra del par por separado. Sincroniza el acceso al par externamente. |

En la compilación predeterminada para arm64, las escrituras de liberación de 128 bits usan `DMB ISHST` para publicar las escrituras anteriores. Si una lectura debe preceder a esa escritura, usa `Acquire` para esa lectura.

## Funciones intrínsecas del compilador

En Linux o WSL2, el instalador usa Go 1.27 o posterior para compilar la última versión del compilador de Atomix. Con `curl`, `tar` y `shasum` instalados, ejecuta estos comandos desde la raíz del repositorio.

```bash
make install-compiler
export GOROOT="$HOME/sdk/go-atomix"
export PATH="$GOROOT/bin:$PATH"
export GOTOOLCHAIN=local
go version
```

Para instalar una versión concreta, exporta `COMPILER_TAG` antes de ejecutar `make install-compiler` y luego asigna `"$HOME/sdk/$COMPILER_TAG"` a `GOROOT`.

Una vez instalado el compilador, `make build` ejecuta `go vet` y compila el paquete. Usa `make test` para ejecutar las pruebas con el detector de carreras, `make verify` para inspeccionar el código ensamblador y `make bench` para ejecutar las pruebas de rendimiento.

En amd64 y arm64 (Linux, macOS y FreeBSD), el compilador inserta directamente las instrucciones para las operaciones admitidas de 32 bits, 64 bits y del tamaño de un puntero. En Linux, riscv64 y loong64 usan rutinas en ensamblador. Consulta la [tabla de instrucciones](intrinsics.md#instruction-mapping) para ver cómo se implementa cada orden.

## Licencia

[MIT](LICENSE).

©2026 [Hayabusa Cloud Co., Ltd.](https://code.hybscloud.com)
