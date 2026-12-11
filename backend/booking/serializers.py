from django.core.exceptions import ValidationError as DjangoValidationError
from django.utils import timezone
from rest_framework import serializers
from .models import User, WeeklySchedule, ClosedDay, FitnessClass, Booking
from .services import validate_slot


class UserSerializer(serializers.ModelSerializer):
    class Meta:
        model = User
        fields = ['id', 'username', 'first_name', 'last_name', 'role']


class ScheduleSerializer(serializers.ModelSerializer):
    class Meta:
        model = WeeklySchedule
        fields = ['id', 'trainer', 'weekday', 'start_time', 'end_time']

    def validate(self, attrs):
        trainer = attrs.get('trainer', getattr(self.instance, 'trainer', None))
        if trainer and trainer.role != User.Role.TRAINER:
            raise serializers.ValidationError('Schedule owner must be a trainer.')
        start = attrs.get('start_time', getattr(self.instance, 'start_time', None))
        end = attrs.get('end_time', getattr(self.instance, 'end_time', None))
        if start and end and start >= end:
            raise serializers.ValidationError('Start time must be before end time.')
        return attrs


class ClosedDaySerializer(serializers.ModelSerializer):
    class Meta:
        model = ClosedDay
        fields = ['id', 'date', 'reason']

    def validate_date(self, value):
        if FitnessClass.objects.filter(cancelled=False, starts_at__date=value, starts_at__gte=timezone.now()).exists():
            raise serializers.ValidationError('Cancel or reassign existing classes before closing this day.')
        return value


class ClassSerializer(serializers.ModelSerializer):
    trainer_name = serializers.CharField(source='trainer.get_full_name', read_only=True)
    booked_count = serializers.SerializerMethodField()
    is_booked = serializers.SerializerMethodField()

    class Meta:
        model = FitnessClass
        fields = ['id', 'title', 'trainer', 'trainer_name', 'starts_at', 'ends_at', 'capacity',
                  'cancelled', 'booked_count', 'is_booked']
        read_only_fields = ['cancelled']

    def get_booked_count(self, obj):
        return obj.bookings.filter(cancelled=False).count()

    def get_is_booked(self, obj):
        request = self.context.get('request')
        return bool(request and request.user.is_authenticated and
                    obj.bookings.filter(member=request.user, cancelled=False).exists())

    def validate(self, attrs):
        if self.instance:
            raise serializers.ValidationError('Use the reassign or cancel action to modify a class.')
        if attrs['starts_at'] <= timezone.now():
            raise serializers.ValidationError('Classes must be in the future.')
        try:
            validate_slot(attrs['trainer'], attrs['starts_at'], attrs['ends_at'])
        except DjangoValidationError as error:
            raise serializers.ValidationError(error.messages)
        return attrs


class BookingSerializer(serializers.ModelSerializer):
    fitness_class = ClassSerializer(read_only=True)

    class Meta:
        model = Booking
        fields = ['id', 'fitness_class', 'cancelled', 'created_at']
