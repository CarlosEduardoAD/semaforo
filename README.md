# semaforo

Pequena reimplementação de um semafóro como estudo pessoal
baseado em [golang.org/x/sync/semaphore](https://github.com/golang/sync/tree/v0.25.0/semaphore).
As melhorias locais são descritas em [UPSTREAM.md](UPSTREAM.md).

Sinta-se à vontade para utilizar, apenas entenda que a biblioteca é uma
reimplementação não oficial e que bugs ou outros riscos não estão relacionados
ao código oficial da lib mas relacionado ao meu código.

Fique a à vontade para contribuir e me contatar caso precise ;)

A implementação usa somente a biblioteca padrão. O upstream fixo em v0.25.0 e
`goleak` são usados pelos tests. O módulo requer Go 1.26.0 ou superior.

## Organização

```text
semaforo/
├── semaphore.go    # implementação completa da biblioteca
├── tests/         # tests, exemplo executável, fuzzing e benchmarks
├── go.mod
├── go.sum
├── LICENSE
├── README.md
└── UPSTREAM.md
```

O pacote importável é `semaphore`, na raiz. Todos os arquivos de teste ficam
em `tests/` e acessam a API pública por import. A API é experimental.

## Uso

O caminho do módulo é `github.com/CarlosEduardoAD/semaforo`. Compartilhe a mesma instância entre
as goroutines cujo acesso deve ser limitado:

```go
import (
    "context"

    semaphore "github.com/CarlosEduardoAD/semaforo"
)

func executar(ctx context.Context, sem *semaphore.Weighted) error {
    if err := sem.Acquire(ctx, 1); err != nil {
        return err
    }
    defer sem.Release(1)

    // Trabalho que ocupa uma unidade até o retorno da função.
    return nil
}

// No ponto que cria e compartilha os recursos:
var sem = semaphore.NewWeighted(2)
```

`NewWeighted(n)` cria capacidade fixa e fila de espera sem limite.
`Acquire(ctx, n)` espera capacidade ou cancelamento; `TryAcquire(n)` tenta
sem esperar. `Release(n)` devolve unidades.

Capacidade e pesos zero são permitidos. Argumentos negativos e liberação
excessiva provocam panic. Uma liberação inválida preserva a ocupação e a fila,
permitindo reutilizar a instância após recuperar o panic. A instância não deve
ser copiada depois de começar a ser utilizada.

A fila não permite ultrapassar pedidos anteriores que ainda não cabem.
O semáforo controla admissões; a sincronização do trabalho é responsabilidade
do chamador. No construtor original, um peso maior que a capacidade aguarda
o contexto terminar sem bloquear os demais pedidos.

## Fila com limite

```go
sem := semaphore.NewWeightedWithQueueLimit(2, 3)
```

São duas unidades de capacidade e até três pedidos esperando. Cada pedido
ocupa uma vaga, independentemente do peso. Aquisições já concedidas não contam
na fila; concessões e cancelamentos liberam vagas. Limite zero permite apenas
aquisições imediatas.

- Fila cheia: `Acquire` retorna `ErrQueueFull`.
- Peso maior que a capacidade: retorna `ErrWeightExceedsCapacity` imediatamente,
  mesmo com fila cheia.
- Contexto já cancelado: tem prioridade sobre ambos os erros.

Use `errors.Is(err, semaphore.ErrQueueFull)` para identificar a rejeição.
Esses erros não retêm capacidade. A verificação do limite e a inserção usam
o mesmo mutex; a configuração é imutável.

O limite restringe a fila interna. O chamador ainda controla quantas goroutines
cria e os recursos usados antes de `Acquire`.

## Usar em outro projeto

Instale direto do repositório público:

```bash
go get github.com/CarlosEduardoAD/semaforo@latest
```

E importe:

```go
import semaphore "github.com/CarlosEduardoAD/semaforo"
```

Execute `go mod tidy` no consumidor para resolver dependências.

## tests e logs

Execute da raiz. `go test` sozinho não procura tests em subpastas.

```bash
go test -race -shuffle=on -count=1 -timeout=60s ./...
go vet ./...
go test -race -run='^TestWeighted_HTTPRequestsWithDebug$' -count=1 -timeout=30s -v ./tests
go test -race -run='^TestWeighted_RejectedRelease' -count=1 -timeout=30s -v ./tests
go test -race -run='^TestWeighted_QueueLimit' -count=1 -timeout=30s -v ./tests
```

[tests/http_demo_test.go](tests/http_demo_test.go) mostra cinco chamadas HTTP
para um servidor local, com duas simultâneas. Os logs acompanham `Acquire`,
HTTP, fechamento da resposta e `Release`. Canais controlam as respostas, sem
sleeps para ordenar o teste.

Os tests de contrato rodam contra a implementação local e o upstream.
As melhorias próprias têm cenários locais. `testing/synctest` coordena os
cenários concorrentes e `goleak` verifica vazamentos ao final da suíte.

## Cobertura, fuzzing e benchmarks

Como a suíte está em outro pacote, use `-coverpkg=.` para medir a implementação:

```bash
mkdir -p results
go test -race -coverpkg=. -coverprofile=results/coverage.out ./tests
go tool cover -func=results/coverage.out
go test -race -run='^$' -fuzz=FuzzWeightedMatchesOracle -fuzztime=10s -parallel=4 -timeout=60s ./tests
go test -run='^$' -bench=. -benchmem -benchtime=1s -count=10 -cpu=1,2,4,8 ./tests > results/benchmarks.txt
```

O fuzzing compara históricos sequenciais válidos. Não demonstra equivalência
para todos os escalonamentos possíveis. Os benchmarks comparam a mesma carga
nas variantes local e upstream; cada operação é um ciclo de aquisição/liberação.
Nos cenários paralelos, há quatro goroutines por unidade de `GOMAXPROCS` e
`b.N` operações no total.

Execute medições sem `-race` e registre Go, dependências e hardware. Os resultados
históricos em `results/baseline.txt` são anteriores às melhorias e à reorganização.

Para formatação e análise estática, com as ferramentas instaladas:

```bash
golangci-lint fmt
golangci-lint run ./...
nilaway ./...
```

## Licença e procedência

Distribuída sob a [licença BSD de três cláusulas](LICENSE). O cabeçalho original permanece em
`semaphore.go`; [UPSTREAM.md](UPSTREAM.md) identifica a origem e as modificações.

Ao redistribuir o código, preserve os avisos e inclua `LICENSE`, inclusive
quando copiar somente `semaphore.go`. A licença também especifica a reprodução
dos avisos na distribuição binária e a restrição de uso dos nomes de Google LLC
e dos contribuidores para endosso sem autorização.
