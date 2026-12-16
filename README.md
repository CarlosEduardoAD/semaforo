# semaforo

Biblioteca experimental de semáforo ponderado em Go, criada como estudo pessoal
a partir de [golang.org/x/sync/semaphore](https://github.com/golang/sync/tree/v0.25.0/semaphore).
As melhorias locais são descritas em [UPSTREAM.md](UPSTREAM.md).

A implementação usa somente a biblioteca padrão. O upstream fixo em v0.25.0 e
`goleak` são usados pelos testes. O módulo requer Go 1.26.0 ou superior.

## Organização

```text
semaforo/
├── semaphore.go    # implementação completa da biblioteca
├── testes/         # testes, exemplo executável, fuzzing e benchmarks
├── go.mod
├── go.sum
├── LICENSE
├── README.md
└── UPSTREAM.md
```

O pacote importável é `semaphore`, na raiz. Todos os arquivos de teste ficam
em `testes/` e acessam a API pública por import. A API é experimental.

## Uso

O caminho atual do módulo é `semaforo`. Compartilhe a mesma instância entre
as goroutines cujo acesso deve ser limitado:

```go
import (
    "context"

    semaphore "semaforo"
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

Enquanto o endereço público não estiver definido, use uma substituição local
no `go.mod` do projeto consumidor:

```go
module example.com/meu-projeto

go 1.26.0

require semaforo v0.0.0

replace semaforo => /caminho/absoluto/para/semaforo
```

O import continua sendo `semaphore "semaforo"`. Execute `go mod tidy` no consumidor.

Para distribuição por `go get`, o `module` precisa ser o endereço real do
repositório; esse mesmo caminho deve ser usado nos imports dos testes e exemplos.
Depois de defini-lo, teste e publique uma versão no repositório. A documentação
oficial descreve [como publicar módulos](https://go.dev/doc/modules/publishing).

## Testes e logs

Execute da raiz. `go test` sozinho não procura testes em subpastas.

```bash
go test -race -shuffle=on -count=1 -timeout=60s ./...
go vet ./...
go test -race -run='^TestWeighted_HTTPRequestsWithDebug$' -count=1 -timeout=30s -v ./testes
go test -race -run='^TestWeighted_RejectedRelease' -count=1 -timeout=30s -v ./testes
go test -race -run='^TestWeighted_QueueLimit' -count=1 -timeout=30s -v ./testes
```

[testes/http_demo_test.go](testes/http_demo_test.go) mostra cinco chamadas HTTP
para um servidor local, com duas simultâneas. Os logs acompanham `Acquire`,
HTTP, fechamento da resposta e `Release`. Canais controlam as respostas, sem
sleeps para ordenar o teste.

Os testes de contrato rodam contra a implementação local e o upstream.
As melhorias próprias têm cenários locais. `testing/synctest` coordena os
cenários concorrentes e `goleak` verifica vazamentos ao final da suíte.

## Cobertura, fuzzing e benchmarks

Como a suíte está em outro pacote, use `-coverpkg=.` para medir a implementação:

```bash
mkdir -p results
go test -race -coverpkg=. -coverprofile=results/coverage.out ./testes
go tool cover -func=results/coverage.out
go test -race -run='^$' -fuzz=FuzzWeightedMatchesOracle -fuzztime=10s -parallel=4 -timeout=60s ./testes
go test -run='^$' -bench=. -benchmem -benchtime=1s -count=10 -cpu=1,2,4,8 ./testes > results/benchmarks.txt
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

Distribuída sob a [licença BSD de três cláusulas](LICENSE), com os avisos de
copyright de The Go Authors preservados. O cabeçalho original permanece em
`semaphore.go`; [UPSTREAM.md](UPSTREAM.md) identifica a origem e as modificações.

Ao redistribuir o código, preserve os avisos e inclua `LICENSE`, inclusive
quando copiar somente `semaphore.go`. A licença também especifica a reprodução
dos avisos na distribuição binária e a restrição de uso dos nomes de Google LLC
e dos contribuidores para endosso sem autorização.
