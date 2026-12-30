FROM eclipse-temurin:21-jdk-jammy
COPY jars/ /opt/spring/
COPY replay /opt/replay
ENV HOME=/tmp
USER 10001:10001
WORKDIR /work
ENTRYPOINT ["/opt/replay"]
