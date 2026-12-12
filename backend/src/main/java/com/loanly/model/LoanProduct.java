package com.loanly.model;

import java.math.BigDecimal;
import jakarta.persistence.*;

@Entity
@Table(name = "loan_products")
public class LoanProduct {
    @Id @GeneratedValue(strategy = GenerationType.IDENTITY)
    public Long id;
    @Column(nullable = false)
    public String name;
    @Column(name = "min_amount", nullable = false)
    public BigDecimal minAmount;
    @Column(name = "max_amount", nullable = false)
    public BigDecimal maxAmount;
    @Column(name = "interest_rate", nullable = false)
    public BigDecimal interestRate;
    @Column(name = "min_tenure_months", nullable = false)
    public int minTenureMonths;
    @Column(name = "max_tenure_months", nullable = false)
    public int maxTenureMonths;
    @Column(nullable = false)
    public boolean active;

    protected LoanProduct() { }

    public LoanProduct(String name, BigDecimal minAmount, BigDecimal maxAmount,
                       BigDecimal interestRate, int minTenureMonths, int maxTenureMonths, boolean active) {
        this.name = name;
        this.minAmount = minAmount;
        this.maxAmount = maxAmount;
        this.interestRate = interestRate;
        this.minTenureMonths = minTenureMonths;
        this.maxTenureMonths = maxTenureMonths;
        this.active = active;
    }
}
