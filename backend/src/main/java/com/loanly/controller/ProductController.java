package com.loanly.controller;

import com.loanly.dto.*;
import com.loanly.mapper.LoanMapper;
import com.loanly.model.LoanProduct;
import com.loanly.repository.ProductRepository;
import jakarta.validation.Valid;
import java.util.List;
import org.springframework.security.core.context.SecurityContextHolder;
import org.springframework.http.HttpStatus;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/products")
public class ProductController {
    private final ProductRepository products;
    public ProductController(ProductRepository products) { this.products = products; }
    @GetMapping
    @Transactional(readOnly = true)
    public List<ProductResponse> list() {
        boolean admin = SecurityContextHolder.getContext().getAuthentication() != null &&
                SecurityContextHolder.getContext().getAuthentication().getAuthorities().stream()
                        .anyMatch(authority -> authority.getAuthority().equals("ROLE_ADMIN"));
        return products.findAll().stream().filter(product -> admin || product.active).map(LoanMapper::product).toList();
    }
    private void copy(LoanProduct product, ProductRequest request) {
        if (request.minAmount().compareTo(request.maxAmount()) > 0 || request.minTenureMonths() > request.maxTenureMonths())
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, "Minimum cannot exceed maximum");
        product.name = request.name().trim(); product.minAmount = request.minAmount(); product.maxAmount = request.maxAmount();
        product.interestRate = request.interestRate(); product.minTenureMonths = request.minTenureMonths();
        product.maxTenureMonths = request.maxTenureMonths(); product.active = request.active();
    }
    @PostMapping
    @ResponseStatus(HttpStatus.CREATED)
    @Transactional
    public ProductResponse create(@Valid @RequestBody ProductRequest request) {
        LoanProduct product = new LoanProduct(request.name(), request.minAmount(), request.maxAmount(), request.interestRate(), request.minTenureMonths(), request.maxTenureMonths(), request.active());
        copy(product, request); return LoanMapper.product(products.save(product));
    }
    @PutMapping("/{id}")
    @Transactional
    public ProductResponse update(@PathVariable Long id, @Valid @RequestBody ProductRequest request) {
        LoanProduct product = get(id); copy(product, request); return LoanMapper.product(product);
    }
    @DeleteMapping("/{id}")
    @ResponseStatus(HttpStatus.NO_CONTENT)
    @Transactional
    public void deactivate(@PathVariable Long id) { get(id).active = false; }
    private LoanProduct get(Long id) { return products.findById(id).orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND, "Product not found")); }
}
