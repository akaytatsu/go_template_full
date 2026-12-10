package entity

// GeneratePasswordProductionCost hasheia com o custo real de produção. Existe
// só para o teste que protege essa constante; o resto da suíte usa o custo mínimo.
func GeneratePasswordProductionCost(raw string) (string, error) {
	return generatePasswordWithCost(raw, productionBcryptCost)
}
