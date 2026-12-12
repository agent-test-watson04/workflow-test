package com.loanly.repository;

import org.springframework.data.jpa.repository.JpaRepository;
import com.loanly.model.LoanProduct;

public interface ProductRepository extends JpaRepository<LoanProduct, Long> { }
