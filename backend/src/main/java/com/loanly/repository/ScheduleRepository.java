package com.loanly.repository;

import java.util.List;
import org.springframework.data.jpa.repository.JpaRepository;
import com.loanly.model.RepaymentSchedule;

public interface ScheduleRepository extends JpaRepository<RepaymentSchedule, Long> {
    List<RepaymentSchedule> findByApplicationIdOrderByInstallment(Long applicationId);
}
