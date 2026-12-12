package com.loanly.controller;

import com.loanly.dto.*;
import com.loanly.model.LoanStatus;
import com.loanly.service.LoanService;
import jakarta.validation.Valid;
import java.security.Principal;
import java.util.List;
import org.springframework.http.HttpStatus;
import org.springframework.web.bind.annotation.*;

@RestController
@RequestMapping("/api")
public class ApplicationController {
    private final LoanService loans;
    public ApplicationController(LoanService loans) { this.loans = loans; }
    @PostMapping("/loans/emi-preview")
    public EmiResponse preview(@Valid @RequestBody EmiRequest request) { return loans.preview(request); }
    @GetMapping("/applications/me")
    public List<ApplicationResponse> mine(Principal principal) { return loans.mine(principal.getName()); }
    @GetMapping("/applications")
    public List<ApplicationResponse> queue(@RequestParam(required = false) LoanStatus status) { return loans.queue(status); }
    @GetMapping("/applications/{id}")
    public ApplicationResponse detail(@PathVariable Long id, Principal principal) { return loans.detail(id, principal.getName()); }
    @PostMapping("/applications")
    @ResponseStatus(HttpStatus.CREATED)
    public ApplicationResponse create(Principal principal, @Valid @RequestBody ApplicationRequest request) { return loans.create(principal.getName(), request); }
    @PutMapping("/applications/{id}")
    public ApplicationResponse update(@PathVariable Long id, Principal principal, @Valid @RequestBody ApplicationRequest request) { return loans.update(id, principal.getName(), request); }
    @PostMapping("/applications/{id}/submit")
    public ApplicationResponse submit(@PathVariable Long id, Principal principal) { return loans.submit(id, principal.getName()); }
    @PostMapping("/applications/{id}/review")
    public ApplicationResponse review(@PathVariable Long id, Principal principal, @Valid @RequestBody DecisionRequest request) { return loans.decision(id, principal.getName(), "review", request.comment()); }
    @PostMapping("/applications/{id}/approve")
    public ApplicationResponse approve(@PathVariable Long id, Principal principal, @Valid @RequestBody DecisionRequest request) { return loans.decision(id, principal.getName(), "approve", request.comment()); }
    @PostMapping("/applications/{id}/reject")
    public ApplicationResponse reject(@PathVariable Long id, Principal principal, @Valid @RequestBody DecisionRequest request) { return loans.decision(id, principal.getName(), "reject", request.comment()); }
    @GetMapping("/applications/{id}/schedule")
    public List<ScheduleResponse> schedule(@PathVariable Long id, Principal principal) { return loans.schedule(id, principal.getName()); }
}
