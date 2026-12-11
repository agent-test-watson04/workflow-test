from django.core.exceptions import ValidationError
from django.core.mail import send_mail
from django.db import transaction
from django.utils import timezone
from .models import ClosedDay, FitnessClass, WeeklySchedule, Booking


def validate_slot(trainer, starts_at, ends_at, exclude_class=None):
    if trainer.role != trainer.Role.TRAINER:
        raise ValidationError('A class must have a trainer.')
    if not starts_at or not ends_at or timezone.is_naive(starts_at) or timezone.is_naive(ends_at) or starts_at >= ends_at:
        raise ValidationError('Provide an ordered, timezone-aware time slot.')
    start = timezone.localtime(starts_at)
    end = timezone.localtime(ends_at)
    if start.date() != end.date():
        raise ValidationError('Classes must start and end on the same studio day.')
    if ClosedDay.objects.filter(date=start.date()).exists():
        raise ValidationError('The studio is closed on this day.')
    if not WeeklySchedule.objects.filter(trainer=trainer, weekday=start.weekday(),
                                         start_time__lte=start.time().replace(tzinfo=None),
                                         end_time__gte=end.time().replace(tzinfo=None)).exists():
        raise ValidationError('This slot is outside the trainer schedule.')
    overlapping = FitnessClass.objects.filter(trainer=trainer, cancelled=False,
                                               starts_at__lt=ends_at, ends_at__gt=starts_at)
    if exclude_class:
        overlapping = overlapping.exclude(pk=exclude_class.pk)
    if overlapping.exists():
        raise ValidationError('The trainer already has a class in this slot.')


def notify_members(fitness_class, subject, message):
    recipients = list(Booking.objects.filter(fitness_class=fitness_class, cancelled=False)
                      .exclude(member__email='').values_list('member__email', flat=True))
    if recipients:
        def send_notifications():
            for email in recipients:
                send_mail(subject, message, None, [email])

        transaction.on_commit(send_notifications)
