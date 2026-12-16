# Referência upstream

- Repositório: https://github.com/golang/sync
- Módulo usado como oráculo: `golang.org/x/sync v0.25.0`
- Commit da versão: `1f920df1e8fcf601d1aaf0f2ea500e1d2ccce105`
- Código de origem: https://github.com/golang/sync/blob/1f920df1e8fcf601d1aaf0f2ea500e1d2ccce105/semaphore/semaphore.go
- Licença BSD de três cláusulas, preservada em [LICENSE](LICENSE).
- A versão requer Go 1.26.0.

## Estado inicial

`semaphore.go` foi copiado do upstream. A única alteração inicial é a remoção
do comentário de importação canônica na declaração do pacote, permitindo
importá-lo pelo caminho de módulo local.

No estado inicial, os panics, o algoritmo, a disposição dos campos e os comentários
originais foram preservados. A preservação do contrato upstream tem precedência sobre
preferências locais de estilo, incluindo evitar panics em bibliotecas.
Exclusões de lint limitadas ao arquivo importado mantêm essa referência fiel.

## Alteração: liberação inválida preserva estado

`Release` agora valida, sob o mutex, se o peso solicitado excede a ocupação
antes de decrementar o contador. Pesos negativos continuam sendo rejeitados
antes de adquirir o mutex. Os panics existentes foram mantidos.

No upstream v0.25.0, uma liberação excessiva decrementa o contador antes do panic.
A garantia adicional local é que uma liberação rejeitada não altera ocupação ou
fila e a instância permanece utilizável após o chamador recuperar o panic.

`testes/release_safety_test.go` testa essa extensão somente na implementação local.
Os testes comuns e o fuzzing continuam usando o upstream fixo como oráculo
para o contrato compartilhado. Nenhuma dependência foi adicionada.

## Alteração: fila opcional com limite

`NewWeightedWithQueueLimit(n, maxWaiters)` habilita um limite de pedidos na fila,
contando cada pedido uma vez e excluindo aquisições já concedidas. A configuração
é imutável; não há redimensionamento. O construtor original e o valor zero de
`Weighted` continuam com fila sem limite.

Na aquisição, a ordem é: verificar cancelamento já observado, tentar a aquisição
imediata sem ultrapassar a fila, rejeitar pesos impossíveis e verificar o limite
antes de criar o canal e inserir o pedido. Verificação e inserção permanecem na
mesma seção crítica. Os caminhos existentes de cancelamento e concessão removem
o pedido da lista e, portanto, liberam sua vaga.

O modo limitado retorna `ErrQueueFull` quando não há vaga de espera e
`ErrWeightExceedsCapacity` para pesos maiores que a capacidade, em vez de deixá-los
esperando fora da fila como no upstream. Esses erros não retêm capacidade.

`testes/bounded_test.go` cobre o contrato novo; `testes/bounded_queue_test.go` cobre liberação
de vagas, FIFO e admissão concorrente. Essas extensões são testadas localmente.
O upstream fixo continua sendo o oráculo do contrato compartilhado. A implementação
usa somente a biblioteca padrão, sem novas dependências ou goroutines internas.

## Organização como biblioteca

A implementação completa, incluindo os erros e o construtor de fila limitada,
fica em `semaphore.go`. O cabeçalho original e o arquivo `LICENSE` são preservados.
Todos os testes, exemplos executáveis, fuzzing e benchmarks ficam em `testes/`,
no pacote `testes_test`, importando a API pública da raiz. O exemplo foi renomeado
de `ExampleWeighted` para `Example` para continuar válido nesse pacote de testes.

O módulo é `semaforo` até que o endereço do repositório seja definido. É possível
consumi-lo a partir de outro módulo usando `replace` local; a distribuição pública
exige o caminho real em `go.mod` e nos imports. Não há módulos aninhados.

## Oráculo

A implementação original é importada diretamente nos testes e benchmarks,
sem `replace`, alias de tipo ou delegação do código local ao upstream.
`go.mod` e `go.sum` fixam a dependência.

Os testes comuns verificam expectativas explícitas contra ambas as versões.
O fuzzing compara resultados passo a passo em históricos sequenciais.
Testes concorrentes verificam invariantes e ordens estabelecidas por barreiras;
resultados de operações simultâneas não precisam ter a mesma ordem entre execuções.

## Evolução

1. Registre a medição da base antes de alterar o algoritmo.
2. Mantenha a dependência do oráculo fixa durante cada experimento.
3. Compare o mesmo contrato e a mesma carga.
4. Documente qualquer mudança intencional de semântica antes de ajustar os testes.
5. Novas APIs, como redimensionamento, exigem especificação e testes próprios.

Os resultados em `results/baseline.txt` registram a base inicial, anterior às
alterações locais. Variações pequenas não demonstram uma otimização.
