from django.contrib.auth.models import AbstractUser
from django.core.validators import MinValueValidator
from django.db import models
from django.db.models import Q, F


class User(AbstractUser):
    class Role(models.TextChoices):
        ADMIN = 'admin', 'Admin'
        TRAINER = 'trainer', 'Trainer'
        MEMBER = 'member', 'Member'

    role = models.CharField(max_length=10, choices=Role.choices, default=Role.MEMBER)
    email = models.EmailField(blank=False)


class WeeklySchedule(models.Model):
    trainer = models.ForeignKey(User, on_delete=models.CASCADE, related_name='schedule')
    weekday = models.PositiveSmallIntegerField(choices=[(day, day) for day in range(7)])
    start_time = models.TimeField()
    end_time = models.TimeField()

    class Meta:
        ordering = ['weekday', 'start_time']
        constraints = [models.CheckConstraint(condition=Q(start_time__lt=F('end_time')), name='schedule_order')]


class ClosedDay(models.Model):
    date = models.DateField(unique=True)
    reason = models.CharField(max_length=200, blank=True)

    class Meta:
        ordering = ['date']


class FitnessClass(models.Model):
    title = models.CharField(max_length=120)
    trainer = models.ForeignKey(User, on_delete=models.PROTECT, related_name='classes')
    starts_at = models.DateTimeField()
    ends_at = models.DateTimeField()
    capacity = models.PositiveIntegerField(validators=[MinValueValidator(1)])
    cancelled = models.BooleanField(default=False)

    class Meta:
        ordering = ['starts_at', 'id']
        constraints = [models.CheckConstraint(condition=Q(ends_at__gt=F('starts_at')), name='class_time_order'),
                       models.CheckConstraint(condition=Q(capacity__gte=1), name='class_positive_capacity')]


class Booking(models.Model):
    fitness_class = models.ForeignKey(FitnessClass, on_delete=models.CASCADE, related_name='bookings')
    member = models.ForeignKey(User, on_delete=models.CASCADE, related_name='bookings')
    cancelled = models.BooleanField(default=False)
    created_at = models.DateTimeField(auto_now_add=True)

    class Meta:
        constraints = [models.UniqueConstraint(fields=['fitness_class', 'member'], name='unique_member_class_booking')]
        ordering = ['-created_at']
