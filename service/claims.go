package service

import "sync"

// claimRegistry mantém os KPIs em processamento nesta instância da aplicação.
// Não é estado persistido (não há coluna de claim): coordenação entre
// múltiplas instâncias fica fora de escopo (Assumptions, FR-012).
type claimRegistry struct {
	mu     sync.Mutex
	ativos map[uint32]struct{}
}

func newClaimRegistry() *claimRegistry {
	return &claimRegistry{ativos: make(map[uint32]struct{})}
}

// TryClaim adquire o claim do KPI de forma atômica: true apenas uma única vez
// até o Release correspondente (FR-017, research R2).
func (r *claimRegistry) TryClaim(kpiID uint32) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ocupado := r.ativos[kpiID]; ocupado {
		return false
	}
	r.ativos[kpiID] = struct{}{}
	return true
}

// Release libera o claim do KPI (idempotente para IDs nunca reivindicados).
func (r *claimRegistry) Release(kpiID uint32) {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.ativos, kpiID)
}

// claims é a instância única por processo (singleton por instância da
// aplicação — FR-012/FR-017).
var claims = newClaimRegistry()

// TryClaim adquire o claim do KPI no registro compartilhado da instância.
func TryClaim(kpiID uint32) bool { return claims.TryClaim(kpiID) }

// Release libera o claim do KPI no registro compartilhado da instância.
func Release(kpiID uint32) { claims.Release(kpiID) }
